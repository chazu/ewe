package ewe

import (
	"context"
	"fmt"
	"os"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

const maxPasses = 16

// Processor resolves function call sites in CUE documents by iteratively
// rewriting the AST until all calls are replaced with their results.
type Processor struct {
	registry *Registry
	pkg      string
}

// NewProcessor creates a Processor that recognizes function calls under the default "op" package.
func NewProcessor(r *Registry) *Processor {
	return &Processor{registry: r, pkg: "op"}
}

// NewProcessorWithPackage creates a Processor that recognizes function calls under the given package name.
func NewProcessorWithPackage(r *Registry, pkg string) *Processor {
	return &Processor{registry: r, pkg: pkg}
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
	for pass := 0; pass < maxPasses; pass++ {
		f, err := parser.ParseFile("input.cue", src)
		if err != nil {
			return cue.Value{}, fmt.Errorf("ewe: parsing CUE source: %w", err)
		}

		calls := p.findCallSites(f)
		if len(calls) == 0 {
			break
		}

		// Compile partial source so we can resolve references for args.
		// Errors here are expected if unresolved refs remain — we ignore them.
		partialSrc := p.compilableSource(src)
		cctx := cuecontext.New()
		partial := cctx.CompileString(partialSrc)

		resolved := 0
		for _, cs := range calls {
			args, argsExpr, err := p.extractArgsWithFallback(cs.argsStruct, partial)
			if err != nil {
				continue // args not yet concrete, skip this pass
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

			cs.field.Value = &ast.StructLit{
				Elts: []ast.Decl{
					&ast.Field{
						Label: ast.NewIdent("args"),
						Value: argsExpr,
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
			return cue.Value{}, fmt.Errorf("ewe: pass %d: no progress, %d unresolved calls: %s",
				pass, len(calls), strings.Join(names, ", "))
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
}

func (p *Processor) findCallSites(f *ast.File) []callSite {
	var sites []callSite
	ast.Walk(f, func(n ast.Node) bool {
		field, ok := n.(*ast.Field)
		if !ok {
			return true
		}
		binExpr, ok := field.Value.(*ast.BinaryExpr)
		if !ok || binExpr.Op != token.AND {
			return true
		}

		fnName, ok := p.matchSelector(binExpr.X)
		if !ok {
			return true
		}

		structLit, ok := binExpr.Y.(*ast.StructLit)
		if !ok {
			return true
		}

		sites = append(sites, callSite{
			field:      field,
			funcName:   fnName,
			argsStruct: structLit,
		})
		return true
	}, nil)
	return sites
}

func (p *Processor) extractArgsWithFallback(s *ast.StructLit, partial cue.Value) ([]any, *ast.ListLit, error) {
	for _, decl := range s.Elts {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		label, err := fieldLabelName(field.Label)
		if err != nil || label != "args" {
			continue
		}

		list, ok := field.Value.(*ast.ListLit)
		if !ok {
			return nil, nil, fmt.Errorf("args field must be a list")
		}

		goArgs := make([]any, len(list.Elts))
		for i, elt := range list.Elts {
			v, err := cueExprToGo(elt)
			if err == nil {
				goArgs[i] = v
				continue
			}

			// AST extraction failed — try resolving reference via compiled value
			refPath := selectorExprToPath(elt)
			if refPath == "" {
				return nil, nil, fmt.Errorf("arg %d: not a literal or resolvable reference", i)
			}
			v, err = resolvePathInValue(partial, refPath)
			if err != nil {
				return nil, nil, fmt.Errorf("arg %d: not yet concrete", i)
			}
			goArgs[i] = v
		}
		return goArgs, list, nil
	}
	return nil, nil, fmt.Errorf("no args field found in struct")
}

// selectorExprToPath converts an AST selector chain like `greeting.result`
// to a dot-separated CUE path string. Returns "" if not a selector chain.
func selectorExprToPath(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		parent := selectorExprToPath(e.X)
		if parent == "" {
			return ""
		}
		sel, ok := e.Sel.(*ast.Ident)
		if !ok {
			return ""
		}
		return parent + "." + sel.Name
	case *ast.Ident:
		return e.Name
	default:
		return ""
	}
}

func resolvePathInValue(v cue.Value, path string) (any, error) {
	looked := v.LookupPath(cue.ParsePath(path))
	if looked.Err() != nil {
		return nil, looked.Err()
	}
	if looked.IncompleteKind() != looked.Kind() {
		return nil, fmt.Errorf("value not concrete")
	}
	return cueValueToGo(looked)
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
		binExpr, ok := field.Value.(*ast.BinaryExpr)
		if !ok || binExpr.Op != token.AND {
			return true
		}
		if _, ok := p.matchSelector(binExpr.X); !ok {
			return true
		}
		field.Value = binExpr.Y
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
