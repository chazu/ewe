// Package resolve binds Ewe names and compiles CUE descriptions using only
// public CUE APIs. It does not evaluate logical queries.
package resolve

import (
	"fmt"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/token"
	"github.com/chazu/ewe/internal/syntax"
)

// Program is a resolved, unevaluated program. All its CUE values belong to
// Context. Treat its syntax, maps, and values as read-only after resolution.
type Program struct {
	Syntax      *syntax.File
	Context     *cue.Context
	Imports     map[string]*syntax.Import
	Protocols   map[string]*Protocol
	Objects     map[string]*Object
	Queries     []*Query
	Expressions map[*syntax.CUEExpr]cue.Value
	environment *environment
}

// Compile instantiates an expression in a CUE parameter scope using the loaded
// import snapshot. It performs no I/O and does not alter Expressions or Syntax.
// Like CUE's Context, a Program must be used by one evaluator at a time.
func (p *Program) Compile(expr *syntax.CUEExpr, scope cue.Value) (cue.Value, error) {
	return p.environment.compile(expr.Text, scope, expr, []piece{{length: len(expr.Text), span: expr.Span}})
}

// BuildDescription rebuilds self-contained exported CUE syntax using the same
// import snapshot. Exported CUE ASTs may retain imports even when inlining was
// requested, so Context.BuildFile alone is insufficient for these descriptions.
func (p *Program) BuildDescription(node ast.Node) (cue.Value, error) {
	var file *ast.File
	switch node := node.(type) {
	case *ast.File:
		file = node
	case ast.Expr:
		file = &ast.File{Decls: []ast.Decl{&ast.EmbedDecl{Expr: node}}}
	default:
		return cue.Value{}, fmt.Errorf("unsupported CUE description %T", node)
	}
	instance := p.environment.base.Context().NewInstance(p.environment.dir, func(_ token.Pos, path string) *build.Instance {
		return p.environment.base.LookupImport(path)
	})
	if err := instance.AddSyntax(file); err != nil {
		return cue.Value{}, err
	}
	if err := instance.Complete(); err != nil {
		return cue.Value{}, err
	}
	value := p.Context.BuildInstance(instance)
	return value, value.Validate()
}

type Protocol struct {
	Syntax    *syntax.Protocol
	Relations map[string]*Relation
}

type Object struct {
	Syntax      *syntax.Object
	Parameters  []*Parameter
	Relations   map[string]*Relation
	Clauses     []*Clause
	FactSources []*FactSource
	Scope       cue.Value // CUE-valued parameters at their declared constraints
}

// FactSource supplies an object's facts from CUE data. Value is compiled in
// the object's declared parameter scope; evaluation recompiles it per instance.
type FactSource struct {
	Syntax *syntax.FactSource
	Value  cue.Value
}

// Fact is one element read from a fact source, its fields in parameter order.
type Fact struct {
	Relation *Relation
	Values   []cue.Value
	Span     syntax.Span
}

type Parameter struct {
	Syntax     *syntax.Parameter
	Protocol   *Protocol // non-nil for an object dependency
	Constraint cue.Value // otherwise a CUE-valued parameter
}

type Relation struct {
	Syntax      *syntax.Relation
	Name        string
	Public      bool
	Constraints []cue.Value
}

type Variable struct{ Name string }

type Term struct {
	Syntax   syntax.Term
	Variable *Variable
	Value    cue.Value // CUE description; can be incomplete
}

// ObjectBinding denotes a constructor invocation or an immutable dependency
// supplied through a protocol parameter. Args are in parameter order.
type ObjectBinding struct {
	Object    *Object
	Parameter *Parameter
	Args      []Argument
	Scope     cue.Value // CUE parameter constraints unified with supplied values
}

type Argument struct {
	Object *ObjectBinding // for a protocol parameter
	Value  cue.Value      // for a CUE-valued parameter
	Syntax *syntax.CUEExpr
}

type Goal struct {
	Syntax   *syntax.Goal
	Receiver *ObjectBinding
	Relation *Relation
	Builtin  string // entails or refine, otherwise empty
	Args     []Term
}

type Clause struct {
	Syntax    *syntax.Clause
	Head      *Goal
	Body      []*Goal
	Variables map[string]*Variable // shared within this clause only
}

type Query struct {
	Syntax    *syntax.Query
	Goal      *Goal
	Variables map[string]*Variable
	Options   cue.Value
}

// Error anchors a resolution diagnostic in Ewe. An underlying CUE error keeps
// its original schema-file positions and is available through Unwrap.
type Error struct {
	Span    syntax.Span
	Message string
	Cause   error
}

func (e *Error) Error() string {
	p := e.Span.Start
	return fmt.Sprintf("%s:%d:%d: %s", p.Filename, p.Line, p.Column, e.Message)
}

func (e *Error) Unwrap() error { return e.Cause }

func errorAt(node syntax.Node, message string, cause error) error {
	return &Error{Span: node.Range(), Message: message, Cause: cause}
}
