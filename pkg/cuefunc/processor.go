package cuefunc

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

// defaultMaxPasses bounds the resolve loop. Passes-needed ≈ the longest
// .result dependency chain (each pass resolves every ready call), not the call
// count, so 16 is generous for realistic populator depth.
const defaultMaxPasses = 16

// Processor resolves function call sites in CUE documents by iteratively
// rewriting the AST until all calls are replaced with their results.
type Processor struct {
	registry  *Registry
	pkg       string
	maxPasses int

	// comprehensionErr records a function call found inside a comprehension
	// body (unsupported). Set during findCallSites, surfaced before the pass
	// loop returns. Reset each pass.
	comprehensionErr error
}

// NewProcessor creates a Processor that recognizes function calls under the default "op" package.
func NewProcessor(r *Registry) *Processor {
	return &Processor{registry: r, pkg: "op", maxPasses: defaultMaxPasses}
}

// NewProcessorWithPackage creates a Processor that recognizes function calls under the given package name.
func NewProcessorWithPackage(r *Registry, pkg string) *Processor {
	return &Processor{registry: r, pkg: pkg, maxPasses: defaultMaxPasses}
}

// WithMaxPasses sets the resolve-loop pass ceiling and returns the Processor for
// chaining. A value <= 0 restores the default. Raise it when a populator has a
// .result dependency chain deeper than the default of 16.
func (p *Processor) WithMaxPasses(n int) *Processor {
	if n <= 0 {
		n = defaultMaxPasses
	}
	p.maxPasses = n
	return p
}

// ProcessFile reads a CUE file and evaluates it, resolving all function calls.
func (p *Processor) ProcessFile(ctx context.Context, filename string) (cue.Value, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return cue.Value{}, fmt.Errorf("ewe: reading file %s: %w", filename, err)
	}
	return p.ProcessSource(ctx, string(data))
}

// ProcessSource parses a CUE source string and evaluates it, resolving all function calls.
func (p *Processor) ProcessSource(ctx context.Context, src string) (cue.Value, error) {
	for pass := 0; pass < p.maxPasses; pass++ {
		f, err := parser.ParseFile("input.cue", src)
		if err != nil {
			return cue.Value{}, fmt.Errorf("ewe: parsing CUE source: %w", err)
		}

		calls := p.findCallSites(f)
		if p.comprehensionErr != nil {
			return cue.Value{}, p.comprehensionErr
		}
		if len(calls) == 0 {
			break
		}

		// Compile partial source so we can resolve references for args. CUE
		// evaluates structs, lists, interpolation, builtin calls, references,
		// and comprehensions for us. Errors here are expected if unresolved
		// refs remain — we ignore them.
		partialSrc := p.compilableSource(src)
		cctx := cuecontext.New()
		partial := cctx.CompileString(partialSrc)

		resolved := 0
		var lastErr error
		for _, cs := range calls {
			args, notReady, err := p.resolveCallArgs(cs, partial)
			if err != nil {
				lastErr = err
				continue // collect; surfaced if the pass makes no progress
			}
			if notReady {
				continue // dependency not yet concrete — retry next pass
			}

			fn, found := p.registry.Get(cs.funcName)
			if !found {
				return cue.Value{}, fmt.Errorf("ewe: unknown function %q", cs.funcName)
			}

			execCtx := ctx
			if fn.Timeout > 0 {
				var cancel context.CancelFunc
				execCtx, cancel = context.WithTimeout(ctx, fn.Timeout)
				defer cancel()
			}

			result, err := fn.Execute(execCtx, args)
			if err != nil {
				return cue.Value{}, fmt.Errorf("ewe: executing %q: %w", cs.funcName, err)
			}

			resultExpr, err := goToCUEExpr(result)
			if err != nil {
				return cue.Value{}, fmt.Errorf("ewe: converting result of %q: %w", cs.funcName, err)
			}

			// Splice {args: <original AST>, result: ...}; reuse the original
			// args node so result rendering is unchanged.
			cs.field.Value = &ast.StructLit{
				Elts: []ast.Decl{
					&ast.Field{
						Label: ast.NewIdent("args"),
						Value: argsFieldValue(cs.argsStruct),
					},
					&ast.Field{
						Label: ast.NewIdent("result"),
						Value: resultExpr,
					},
				},
			}
			resolved++
		}

		if resolved == 0 {
			names := make([]string, len(calls))
			for i, cs := range calls {
				names[i] = cs.funcName
			}
			msg := fmt.Sprintf("ewe: pass %d: no progress, %d unresolved calls: %s",
				pass, len(calls), strings.Join(names, ", "))
			if lastErr != nil {
				return cue.Value{}, fmt.Errorf("%s: %w", msg, lastErr)
			}
			return cue.Value{}, fmt.Errorf("%s", msg)
		}

		p.stripImport(f)

		b, err := format.Node(f)
		if err != nil {
			return cue.Value{}, fmt.Errorf("ewe: formatting AST: %w", err)
		}
		src = string(b)

		if resolved == len(calls) {
			break // all resolved this pass, no need to re-parse
		}
	}

	cctx := cuecontext.New()
	val := cctx.CompileString(src)
	if val.Err() != nil {
		return cue.Value{}, fmt.Errorf("ewe: compiling result: %w", val.Err())
	}
	return val, nil
}

type callSite struct {
	field      *ast.Field
	funcName   string
	argsStruct *ast.StructLit
	path       cue.Path // full path to this field in the document
}

// findCallSites walks the document, threading a cue.Path to each field, and
// collects every function call site (op.#X & {…}). It does not descend into a
// call's own args, and rejects calls inside comprehension bodies (recorded in
// p.comprehensionErr).
func (p *Processor) findCallSites(f *ast.File) []callSite {
	p.comprehensionErr = nil
	var sites []callSite
	pkg := packageName(f) // "" → "_" for hidden-label resolution

	var walk func(decls []ast.Decl, prefix []cue.Selector)
	walk = func(decls []ast.Decl, prefix []cue.Selector) {
		for _, d := range decls {
			if c, ok := d.(*ast.Comprehension); ok {
				// Effects inside comprehensions are unsupported — detect & error.
				p.flagComprehensionCalls(c, prefix)
				continue
			}
			field, ok := d.(*ast.Field)
			if !ok {
				continue // embeddings, attributes, etc. — not addressable
			}
			sel, ok := labelSelector(field.Label, pkg)
			if !ok {
				continue // dynamic/interpolated label — not addressable
			}
			here := append(append([]cue.Selector{}, prefix...), sel)

			if fn, args, isCall := p.matchCall(field.Value); isCall {
				sites = append(sites, callSite{
					field:      field,
					funcName:   fn,
					argsStruct: args,
					path:       cue.MakePath(here...),
				})
				continue // do not descend into a call's own args
			}

			switch v := field.Value.(type) {
			case *ast.StructLit:
				walk(v.Elts, here)
			case *ast.ListLit:
				for i, e := range v.Elts {
					switch el := e.(type) {
					case *ast.StructLit:
						walk(el.Elts, append(append([]cue.Selector{}, here...), cue.Index(i)))
					case *ast.Comprehension:
						p.flagComprehensionCalls(el, here)
					default:
						if _, _, isCall := p.matchCall(e); isCall {
							// A bare call as a list element has no field label,
							// so it is not path-addressable.
							p.comprehensionErr = fmt.Errorf(
								"ewe: function call as a bare list element is not supported (at %v[%d]); "+
									"give it a named field", cue.MakePath(here...), i)
						}
					}
				}
			}
		}
	}
	walk(f.Decls, nil)
	return sites
}

// matchCall reports whether expr is a function call (pkg.#Name & {…}) and
// returns the function name and its struct literal.
func (p *Processor) matchCall(expr ast.Expr) (string, *ast.StructLit, bool) {
	binExpr, ok := expr.(*ast.BinaryExpr)
	if !ok || binExpr.Op != token.AND {
		return "", nil, false
	}
	fnName, ok := p.matchSelector(binExpr.X)
	if !ok {
		return "", nil, false
	}
	structLit, ok := binExpr.Y.(*ast.StructLit)
	if !ok {
		return "", nil, false
	}
	return fnName, structLit, true
}

// flagComprehensionCalls records a friendly error if a comprehension body
// contains a function call (an unsupported effect).
func (p *Processor) flagComprehensionCalls(c *ast.Comprehension, prefix []cue.Selector) {
	ast.Walk(c, func(n ast.Node) bool {
		if f, ok := n.(*ast.Field); ok {
			if _, _, isCall := p.matchCall(f.Value); isCall {
				p.comprehensionErr = fmt.Errorf(
					"ewe: function call inside a comprehension is not supported (near %v); "+
						"compute the list with pure CUE and pass it to a batch effect instead",
					cue.MakePath(prefix...))
			}
		}
		return true
	}, nil)
}

// labelSelector maps an AST field label to a typed cue.Selector. Hidden labels
// (_foo) and definitions (#Foo) get their typed selectors — this is what makes
// hidden-field call sites addressable. Returns false for dynamic/interpolated
// labels, which are not path-addressable.
func labelSelector(label ast.Label, pkg string) (cue.Selector, bool) {
	switch l := label.(type) {
	case *ast.Ident:
		n := l.Name
		switch {
		case strings.HasPrefix(n, "#"):
			return cue.Def(n), true
		case strings.HasPrefix(n, "_"):
			return cue.Hid(n, pkgOrUnderscore(pkg)), true
		default:
			return cue.Str(n), true
		}
	case *ast.BasicLit:
		if l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil {
				return cue.Str(s), true
			}
		}
	}
	return cue.Selector{}, false
}

// packageName returns the file's package clause name, or "" if package-less.
func packageName(f *ast.File) string {
	for _, d := range f.Decls {
		if pkg, ok := d.(*ast.Package); ok && pkg.Name != nil {
			return pkg.Name.Name
		}
	}
	return ""
}

// pkgOrUnderscore returns the package identifier CUE uses to scope hidden
// fields. A package-less file scopes them under "_"; a file with `package foo`
// (compiled via CompileString, no module) scopes them under ":foo".
func pkgOrUnderscore(pkg string) string {
	if pkg == "" {
		return "_"
	}
	return ":" + pkg
}

// resolveCallArgs evaluates the call's `args` list in the partial compile and
// returns it as Go values. notReady=true means a dependency (another call's
// .result) is not yet concrete — retry next pass.
func (p *Processor) resolveCallArgs(cs callSite, partial cue.Value) (args []any, notReady bool, err error) {
	argsVal := partial.LookupPath(cs.path.Append(cue.Str("args")))
	if !argsVal.Exists() {
		return nil, true, nil // args field/path not present yet
	}
	if e := argsVal.Validate(cue.Concrete(true)); e != nil {
		return nil, true, nil // references an unexecuted .result, or otherwise incomplete
	}
	v, e := cueValueToGo(argsVal)
	if e != nil {
		return nil, false, fmt.Errorf("args: %w", e)
	}
	list, ok := v.([]any)
	if !ok {
		return nil, false, fmt.Errorf("args must be a list, got %T", v)
	}
	return list, false, nil
}

// argsFieldValue extracts the original `args:` field value from a call's struct
// literal, so the spliced result reuses the unmodified args AST.
func argsFieldValue(s *ast.StructLit) ast.Expr {
	for _, decl := range s.Elts {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		if name, err := fieldLabelName(field.Label); err == nil && name == "args" {
			return field.Value
		}
	}
	// No args field: render an empty list rather than nil.
	return &ast.ListLit{}
}

// compilableSource creates a version of src that CUE can compile for reference
// resolution. Strips the op import and replaces unresolved function call patterns
// (op.#X & { ... }) with just the struct literal, so CUE doesn't choke on
// undefined package references.
func (p *Processor) compilableSource(src string) string {
	f, err := parser.ParseFile("", src)
	if err != nil {
		return src
	}
	p.stripImport(f)
	ast.Walk(f, func(n ast.Node) bool {
		field, ok := n.(*ast.Field)
		if !ok {
			return true
		}
		if _, args, isCall := p.matchCall(field.Value); isCall {
			field.Value = args
		}
		return true
	}, nil)
	b, err := format.Node(f)
	if err != nil {
		return src
	}
	return string(b)
}

func (p *Processor) matchSelector(expr ast.Expr) (string, bool) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}

	ident, ok := sel.X.(*ast.Ident)
	if !ok || ident.Name != p.pkg {
		return "", false
	}

	selIdent, ok := sel.Sel.(*ast.Ident)
	if !ok {
		return "", false
	}
	name := selIdent.Name
	if !strings.HasPrefix(name, "#") {
		return "", false
	}
	return name, true
}

func (p *Processor) stripImport(f *ast.File) {
	filtered := make([]ast.Decl, 0, len(f.Decls))
	for _, decl := range f.Decls {
		importDecl, ok := decl.(*ast.ImportDecl)
		if !ok {
			filtered = append(filtered, decl)
			continue
		}

		var kept []*ast.ImportSpec
		for _, spec := range importDecl.Specs {
			path := strings.Trim(spec.Path.Value, "\"")
			if path == p.pkg {
				continue
			}
			kept = append(kept, spec)
		}

		if len(kept) > 0 {
			importDecl.Specs = kept
			filtered = append(filtered, importDecl)
		}
	}
	f.Decls = filtered
}
