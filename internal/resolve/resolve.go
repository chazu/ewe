package resolve

import (
	"fmt"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/load"
	"github.com/chazu/ewe/internal/syntax"
)

// Resolve loads CUE imports and binds an already-parsed Ewe file. config is
// copied before adding the virtual import bridge. By default its directory is
// the Ewe file's directory, and CUE discovers cue.mod in the normal way.
func Resolve(file *syntax.File, config *load.Config) (*Program, error) {
	if file == nil {
		return nil, fmt.Errorf("resolve: nil syntax file")
	}
	p := &Program{Syntax: file, Imports: make(map[string]*syntax.Import), Protocols: make(map[string]*Protocol), Objects: make(map[string]*Object), Expressions: make(map[*syntax.CUEExpr]cue.Value)}
	r := &resolver{program: p}
	var imports []*syntax.Import
	names := make(map[string]bool)
	for _, decl := range file.Decls {
		var name string
		switch decl := decl.(type) {
		case *syntax.Import:
			name = decl.Alias
			p.Imports[name] = decl
			imports = append(imports, decl)
		case *syntax.Protocol:
			name = decl.Name
			protocol := &Protocol{Syntax: decl, Relations: make(map[string]*Relation)}
			p.Protocols[name] = protocol
			r.protocols = append(r.protocols, protocol)
		case *syntax.Object:
			name = decl.Name
			object := &Object{Syntax: decl, Relations: make(map[string]*Relation)}
			p.Objects[name] = object
			r.objects = append(r.objects, object)
		case *syntax.Query:
			continue
		}
		if names[name] {
			return nil, errorAt(decl, "duplicate global name "+name, nil)
		}
		names[name] = true
	}
	env, err := loadEnvironment(p, imports, config)
	if err != nil {
		return nil, err
	}
	r.env = env
	p.environment = env
	// Bind all signatures before any clauses or queries, allowing forward
	// references and recursive relationships between objects.
	for _, protocol := range r.protocols {
		for _, declaration := range protocol.Syntax.Relations {
			relation, err := r.relation(declaration, cue.Value{})
			if err != nil {
				return nil, err
			}
			relation.Public = true
			if protocol.Relations[relation.Name] != nil {
				return nil, errorAt(declaration, "duplicate relation "+relation.Name, nil)
			}
			protocol.Relations[relation.Name] = relation
		}
	}
	for _, object := range r.objects {
		if err := r.signature(object); err != nil {
			return nil, err
		}
	}
	for _, object := range r.objects {
		for _, member := range object.Syntax.Members {
			switch declaration := member.(type) {
			case *syntax.Clause:
				clause, err := r.clause(object, declaration)
				if err != nil {
					return nil, err
				}
				object.Clauses = append(object.Clauses, clause)
			case *syntax.FactSource:
				source, err := r.factSource(object, declaration)
				if err != nil {
					return nil, err
				}
				object.FactSources = append(object.FactSources, source)
			}
		}
	}
	for _, decl := range file.Decls {
		if declaration, ok := decl.(*syntax.Query); ok {
			query, err := r.query(declaration)
			if err != nil {
				return nil, err
			}
			p.Queries = append(p.Queries, query)
		}
	}
	return p, nil
}

type resolver struct {
	program   *Program
	env       *environment
	protocols []*Protocol
	objects   []*Object
}

func (r *resolver) relation(decl *syntax.Relation, scope cue.Value) (*Relation, error) {
	if reserved(decl.Name) {
		return nil, errorAt(decl, "relation name "+decl.Name+" is reserved", nil)
	}
	relation := &Relation{Syntax: decl, Name: decl.Name, Public: decl.Public}
	names := make(map[string]bool)
	for i := range decl.Parameters {
		parameter := &decl.Parameters[i]
		if names[parameter.Name] {
			return nil, errorAt(parameter, "duplicate parameter "+parameter.Name, nil)
		}
		names[parameter.Name] = true
		value, err := r.env.expression(parameter.Constraint, scope)
		if err != nil {
			return nil, err
		}
		relation.Constraints = append(relation.Constraints, value)
	}
	return relation, nil
}

func (r *resolver) signature(object *Object) error {
	seen := make(map[string]bool)
	var text strings.Builder
	var pieces []piece
	text.WriteString("{\n")
	for i := range object.Syntax.Parameters {
		declaration := &object.Syntax.Parameters[i]
		name := declaration.Name
		if seen[name] || r.program.Imports[name] != nil {
			return errorAt(declaration, "duplicate or import-shadowing object parameter "+name, nil)
		}
		seen[name] = true
		parameter := &Parameter{Syntax: declaration}
		if identifier, ok := declaration.Constraint.Expr.(*ast.Ident); ok {
			parameter.Protocol = r.program.Protocols[identifier.Name]
		}
		object.Parameters = append(object.Parameters, parameter)
		if parameter.Protocol == nil {
			fmt.Fprintf(&text, "%s: ", name)
			pieces = append(pieces, piece{offset: text.Len(), length: len(declaration.Constraint.Text), span: declaration.Constraint.Span})
			text.WriteString(declaration.Constraint.Text)
			text.WriteString("\n")
		}
	}
	text.WriteString("}")
	scope, err := r.env.compile(text.String(), cue.Value{}, object.Syntax, pieces)
	if err != nil {
		return err
	}
	object.Scope = scope
	for _, parameter := range object.Parameters {
		if parameter.Protocol == nil {
			parameter.Constraint = scope.LookupPath(parameterPath(parameter.Syntax.Name))
			r.program.Expressions[parameter.Syntax.Constraint] = parameter.Constraint
		}
	}
	implemented := make(map[string]bool)
	for _, name := range object.Syntax.Implements {
		protocol := r.program.Protocols[name]
		if protocol == nil {
			return errorAt(object.Syntax, "unknown protocol "+name, nil)
		}
		if implemented[name] {
			return errorAt(object.Syntax, "duplicate implemented protocol "+name, nil)
		}
		implemented[name] = true
		for _, declaration := range protocol.Syntax.Relations {
			relation := protocol.Relations[declaration.Name]
			if previous := object.Relations[relation.Name]; previous != nil && !sameRelation(previous, relation) {
				return errorAt(object.Syntax, "conflicting protocol relation "+relation.Name, nil)
			}
			copy := *relation
			object.Relations[relation.Name] = &copy
		}
	}
	declared := make(map[string]bool)
	for _, member := range object.Syntax.Members {
		declaration, ok := member.(*syntax.Relation)
		if !ok {
			continue
		}
		if declared[declaration.Name] {
			return errorAt(declaration, "duplicate relation "+declaration.Name, nil)
		}
		declared[declaration.Name] = true
		relation, err := r.relation(declaration, scope)
		if err != nil {
			return err
		}
		if inherited := object.Relations[relation.Name]; inherited != nil {
			if !sameRelation(inherited, relation) {
				return errorAt(declaration, "relation "+relation.Name+" does not match its protocol constraints", nil)
			}
			// A protocol declares a public relation even if the object restates
			// its signature without repeating the public modifier.
			relation.Public = true
		}
		object.Relations[relation.Name] = relation
	}
	return nil
}

func sameRelation(a, b *Relation) bool {
	if len(a.Constraints) != len(b.Constraints) {
		return false
	}
	for i := range a.Constraints {
		if !equivalent(a.Constraints[i], b.Constraints[i]) {
			return false
		}
	}
	return true
}

func conforms(relations map[string]*Relation, protocol *Protocol) error {
	for _, declaration := range protocol.Syntax.Relations {
		expected := protocol.Relations[declaration.Name]
		actual := relations[expected.Name]
		if actual == nil || !actual.Public {
			return fmt.Errorf("missing public relation %s", expected.Name)
		}
		if !sameRelation(actual, expected) {
			return fmt.Errorf("relation %s has different argument constraints", expected.Name)
		}
	}
	return nil
}
