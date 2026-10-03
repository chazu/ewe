// Package resolve binds Ewe names and compiles CUE descriptions using only
// public CUE APIs. It does not evaluate logical queries.
package resolve

import (
	"fmt"

	"cuelang.org/go/cue"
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
}

type Protocol struct {
	Syntax    *syntax.Protocol
	Relations map[string]*Relation
}

type Object struct {
	Syntax     *syntax.Object
	Parameters []*Parameter
	Relations  map[string]*Relation
	Clauses    []*Clause
	Scope      cue.Value // CUE-valued parameters at their declared constraints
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
