package resolve

import (
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/load"
	cueparser "cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
	"github.com/chazu/ewe/internal/syntax"
)

type environment struct {
	program *Program
	base    *build.Instance
	dir     string
	imports []*syntax.Import
}

// loadEnvironment loads all declared imports once, including unused imports.
// The bridge is an in-memory overlay; no generated CUE files are written.
func loadEnvironment(p *Program, imports []*syntax.Import, config *load.Config) (*environment, error) {
	cfg := load.Config{}
	if config != nil {
		cfg = *config
	}
	if cfg.Dir == "" {
		cfg.Dir = filepath.Dir(p.Syntax.Span.Start.Filename)
	}
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, errorAt(p.Syntax, "CUE module directory: "+err.Error(), err)
	}
	cfg.Dir = dir
	cfg.Overlay = maps.Clone(cfg.Overlay)
	if cfg.Overlay == nil {
		cfg.Overlay = make(map[string]load.Source)
	}
	filename := filepath.Join(dir, "ewe__imports__.cue")
	var text strings.Builder
	var pieces []piece
	for _, imp := range imports {
		pieces = append(pieces, piece{offset: text.Len(), length: len(importSource(imp)), span: imp.Span})
		text.WriteString(importSource(imp))
		// Referencing every alias makes the loader retain every dependency.
		// No value from this bridge is used as an Ewe description.
	}
	for i, imp := range imports {
		// A quoted label containing ':' cannot collide with a CUE identifier.
		fmt.Fprintf(&text, "%q: %s\n", fmt.Sprintf("ewe-import:%d", i), imp.Alias)
	}
	if len(imports) == 0 {
		text.WriteString("{}\n")
	}
	cfg.Overlay[filename] = load.FromString(text.String())
	instances := load.Instances([]string{filename}, &cfg)
	if len(instances) != 1 {
		return nil, errorAt(p.Syntax, "expected one CUE import environment", nil)
	}
	base := instances[0]
	if base.Err != nil {
		return nil, cueDiagnostic(p.Syntax, p.Syntax, base.Err, filename, 0, pieces, "CUE import")
	}
	p.Context = cuecontext.New()
	// Import packages may contain incomplete schemas; concrete validation would
	// incorrectly reject them. Check ordinary CUE errors without choosing defaults.
	for _, dependency := range base.Imports {
		value := p.Context.BuildInstance(dependency)
		if err := value.Validate(); err != nil {
			anchor := syntax.Node(p.Syntax)
			for _, imp := range imports {
				if base.LookupImport(imp.Path) == dependency {
					anchor = imp
					break
				}
			}
			return nil, errorAt(anchor, "CUE import: "+err.Error(), err)
		}
	}
	return &environment{program: p, base: base, dir: dir, imports: imports}, nil
}

func importSource(imp *syntax.Import) string {
	return "import " + imp.Alias + " " + strconv.Quote(imp.Path) + "\n"
}

// expressionFile names the virtual file holding each compiled Ewe expression.
const expressionFile = "ewe__expression__.cue"

func (e *environment) expressionPath() string { return filepath.Join(e.dir, expressionFile) }

type piece struct {
	offset, length int
	span           syntax.Span
}

func (e *environment) expression(expr *syntax.CUEExpr, scope cue.Value) (cue.Value, error) {
	if value, ok := e.program.Expressions[expr]; ok {
		return value, nil
	}
	value, err := e.compile(expr.Text, scope, expr, []piece{{length: len(expr.Text), span: expr.Span}})
	if err == nil {
		e.program.Expressions[expr] = value
	}
	return value, err
}

// compile creates a fresh CUE AST and a root embedding, rather than placing a
// value in a CUE definition (which would change struct closedness). Fresh ASTs
// keep CUE's identifier resolution from mutating the caller's Ewe syntax tree.
func (e *environment) compile(text string, scope cue.Value, anchor syntax.Node, pieces []piece) (cue.Value, error) {
	version := cueparser.NewConfig(cueparser.ParseComments, cueparser.AllErrors)
	// The public AST records the loader's effective language version. Avoid
	// build.Instance.ModuleFile, whose field type belongs to a CUE internal
	// package even though the field itself is exported.
	if len(e.base.Files) > 0 && e.base.Files[0].LanguageVersion != "" {
		version = version.Apply(cueparser.Version(e.base.Files[0].LanguageVersion))
	}
	expr, err := cueparser.ParseExpr("expression.cue", text, version)
	if err != nil {
		return cue.Value{}, cueDiagnostic(e.program.Syntax, anchor, err, "expression.cue", 0, pieces, "CUE expression")
	}
	names := freeNames(expr)
	var prefix strings.Builder
	for _, imp := range e.imports {
		if names[imp.Alias] {
			prefix.WriteString(importSource(imp))
		}
	}
	filename := e.expressionPath()
	f, err := cueparser.ParseFile(filename, prefix.String()+text, version)
	if err != nil {
		return cue.Value{}, cueDiagnostic(e.program.Syntax, anchor, err, filename, prefix.Len(), pieces, "CUE expression")
	}
	instance := e.base.Context().NewInstance(e.dir, func(_ token.Pos, path string) *build.Instance {
		return e.base.LookupImport(path)
	})
	if err := instance.AddSyntax(f); err != nil {
		return cue.Value{}, cueDiagnostic(e.program.Syntax, anchor, err, filename, prefix.Len(), pieces, "CUE expression")
	}
	if err := instance.Complete(); err != nil {
		return cue.Value{}, cueDiagnostic(e.program.Syntax, anchor, err, filename, prefix.Len(), pieces, "CUE expression")
	}
	var options []cue.BuildOption
	if scope.Exists() {
		options = append(options, cue.Scope(scope))
	}
	value := e.program.Context.BuildInstance(instance, options...)
	if err := value.Validate(); err != nil {
		return cue.Value{}, cueDiagnostic(e.program.Syntax, anchor, err, filename, prefix.Len(), pieces, "CUE expression")
	}
	return value, nil
}

// freeNames distinguishes references from labels, selectors, and CUE-local
// bindings. This prevents an imported alias from breaking same-named fields.
func freeNames(expr ast.Expr) map[string]bool {
	out := make(map[string]bool)
	var parents []ast.Node
	ast.Walk(expr, func(node ast.Node) bool {
		var parent ast.Node
		if len(parents) > 0 {
			parent = parents[len(parents)-1]
		}
		if ident, ok := node.(*ast.Ident); ok && ident.Node == nil {
			reference := true
			switch parent := parent.(type) {
			case *ast.Field:
				reference = parent.Label != node
			case *ast.SelectorExpr:
				reference = parent.Sel != node
			case *ast.Alias:
				reference = parent.Ident != node
			case *ast.LetClause:
				reference = parent.Ident != node
			case *ast.ForClause:
				reference = parent.Key != node && parent.Value != node
			}
			if reference {
				out[ident.Name] = true
			}
		}
		parents = append(parents, node)
		return true
	}, func(ast.Node) { parents = parents[:len(parents)-1] })
	return out
}

func cueDiagnostic(file *syntax.File, anchor syntax.Node, err error, filename string, prefix int, pieces []piece, context string) error {
	span := anchor.Range()
	diagnostics := cueerrors.Errors(err)
	message := err.Error()
	if len(diagnostics) > 0 {
		first := diagnostics[0]
		message = first.Error()
		positions := cueerrors.Positions(first)
		for _, pos := range positions {
			if pos.Filename() != filename {
				continue
			}
			offset := pos.Offset() - prefix
			for _, segment := range pieces {
				if offset >= segment.offset && offset <= segment.offset+segment.length {
					original := segment.span.Start.Offset + offset - segment.offset
					// Imports are rewritten directives, rather than exact CUE
					// fragments: keep their original declaration as the anchor.
					if context == "CUE import" {
						span = segment.span
					} else {
						position := sourcePosition(file, original)
						span = syntax.Span{Start: position, End: position}
					}
					return &Error{Span: span, Message: context + ": " + message, Cause: err}
				}
			}
		}
	}
	return &Error{Span: span, Message: context + ": " + message, Cause: err}
}

func sourcePosition(file *syntax.File, offset int) syntax.Position {
	offset = max(0, min(offset, len(file.Source)))
	prefix := file.Source[:offset]
	return syntax.Position{Filename: file.Span.Start.Filename, Offset: offset, Line: strings.Count(prefix, "\n") + 1, Column: offset - strings.LastIndex(prefix, "\n")}
}

// Equivalent is deliberately conservative. Defaults and closedness participate
// in both directions of subsumption; no defaults are selected with Final.
func equivalent(a, b cue.Value) bool {
	return a.Subsume(b, cue.Raw()) == nil && b.Subsume(a, cue.Raw()) == nil
}

func compatible(a, b cue.Value) error { return a.Unify(b).Validate() }

func parameterPath(name string) cue.Path {
	if strings.HasPrefix(name, "_") {
		return cue.MakePath(cue.Hid(name, "_"))
	}
	if strings.HasPrefix(name, "#") {
		return cue.MakePath(cue.Def(name))
	}
	return cue.MakePath(cue.Str(name))
}

// subexpression retains original source coordinates for a constructor's CUE
// argument. Nodes themselves are never handed to the mutating CUE compiler.
func subexpression(parent *syntax.CUEExpr, expr ast.Expr, file *syntax.File) *syntax.CUEExpr {
	base := parent.Expr.Pos().Offset()
	start, end := expr.Pos().Offset()-base, expr.End().Offset()-base
	startPosition := sourcePosition(file, parent.Span.Start.Offset+start)
	endPosition := sourcePosition(file, parent.Span.Start.Offset+end)
	return &syntax.CUEExpr{Located: syntax.Located{Span: syntax.Span{Start: startPosition, End: endPosition}}, Expr: expr, Text: parent.Text[start:end]}
}
