// Package syntax describes Ewe source without loading modules or evaluating it.
package syntax

import cueast "cuelang.org/go/cue/ast"

// Position identifies a byte offset and a one-based line and byte column.
type Position struct {
	Filename string
	Offset   int
	Line     int
	Column   int
}

// Span is a half-open interval in the original Ewe source.
type Span struct {
	Start Position
	End   Position
}

type Node interface {
	Range() Span
}

// Located supplies the original source span for a node.
type Located struct{ Span Span }

func (n Located) Range() Span { return n.Span }

type File struct {
	Located
	Source string
	Decls  []Decl
}

type Decl interface {
	Node
	decl()
}

type Import struct {
	Located
	Path  string
	Alias string
}

func (*Import) decl() {}

type Protocol struct {
	Located
	Name      string
	Relations []*Relation
}

func (*Protocol) decl() {}

type Object struct {
	Located
	Name       string
	Parameters []Parameter
	Implements []string
	Members    []Member
}

func (*Object) decl() {}

type Member interface {
	Node
	member()
}

type Relation struct {
	Located
	Name       string
	Public     bool
	Parameters []Parameter
}

func (*Relation) member() {}

// Parameter constraints are syntax only. Resolution determines whether a
// name denotes an imported CUE definition or an Ewe protocol.
type Parameter struct {
	Located
	Name       string
	Constraint *CUEExpr
}

// Clause is a fact when Rule is false; otherwise Body is a conjunction of goals.
type Clause struct {
	Located
	Head Goal
	Rule bool
	Body []Goal
}

func (*Clause) member() {}

// FactSource is `facts <cue-expr>`. Resolution, not parsing, checks that the
// expression's fields name relations and hold lists of parameter-keyed structs.
type FactSource struct {
	Located
	Expr *CUEExpr
}

func (*FactSource) member() {}

type Query struct {
	Located
	Goal    Goal
	Options *CUEExpr
}

func (*Query) decl() {}

type Goal struct {
	Located
	Receiver *ObjectRef // nil for an unqualified relation
	Relation string
	Args     []Term
}

// ObjectRef represents source or analysis(observed) in an object-directed goal.
// Arguments are syntax; bare names are resolved as object references later.
type ObjectRef struct {
	Located
	Name         string
	Instantiated bool
	Args         []Term
}

type Term interface {
	Node
	term()
}

type Variable struct {
	Located
	Name string // excludes the leading ?
}

func (*Variable) term() {}

// CUEExpr retains the public CUE AST, the exact fragment supplied to CUE, and
// its span in the Ewe file. Positions inside Expr are relative to Text; add
// Span.Start.Offset to map their byte offsets into File.Source.
// Explicit records the cue marker in `cue { ... }`; Span covers the expression
// itself, excluding that marker. CUE syntax is never rewritten to encode Ewe
// logical variables.
type CUEExpr struct {
	Located
	Expr     cueast.Expr
	Text     string
	Explicit bool
}

func (*CUEExpr) term() {}
