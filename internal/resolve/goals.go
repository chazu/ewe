package resolve

import (
	"fmt"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"github.com/chazu/ewe/internal/syntax"
)

func builtinArity(name string) int {
	switch name {
	case "entails", "less":
		return 2
	case "refine", "field":
		return 3
	default:
		return -1
	}
}

func reserved(name string) bool { return name == "facts" || builtinArity(name) >= 0 }

func (r *resolver) clause(object *Object, declaration *syntax.Clause) (*Clause, error) {
	if declaration.Head.Receiver != nil || reserved(declaration.Head.Relation) {
		return nil, errorAt(&declaration.Head, "clause head must name a local relation", nil)
	}
	clause := &Clause{Syntax: declaration, Variables: make(map[string]*Variable)}
	head, err := r.goal(object, &declaration.Head, clause.Variables)
	if err != nil {
		return nil, err
	}
	clause.Head = head
	if !declaration.Rule {
		// Validate asserted descriptions against the declared relation domain.
		// Keep the source values intact: compatibility is not entailment.
		for i, term := range head.Args {
			if term.Variable == nil {
				if err := compatible(head.Relation.Constraints[i], term.Value); err != nil {
					return nil, errorAt(term.Syntax, fmt.Sprintf("fact argument %d conflicts with relation %s: %v", i+1, head.Relation.Name, err), err)
				}
			}
		}
	}
	for i := range declaration.Body {
		goal, err := r.goal(object, &declaration.Body[i], clause.Variables)
		if err != nil {
			return nil, err
		}
		clause.Body = append(clause.Body, goal)
	}
	return clause, nil
}

func (r *resolver) query(declaration *syntax.Query) (*Query, error) {
	query := &Query{Syntax: declaration, Variables: make(map[string]*Variable)}
	goal, err := r.goal(nil, &declaration.Goal, query.Variables)
	if err != nil {
		return nil, err
	}
	query.Goal = goal
	if declaration.Options != nil {
		value, err := r.env.expression(declaration.Options, cue.Value{})
		if err != nil {
			return nil, err
		}
		schema := r.program.Context.CompileString(`#Options: {
    work_limit?: int & >=0 & <=9223372036854775807
    time_limit_ms?: int & >0 & <=9223372036854
    explain?: bool
}`).LookupPath(cue.MakePath(cue.Def("#Options")))
		options := schema.Unify(value)
		if err := options.Validate(cue.Concrete(true)); err != nil {
			return nil, errorAt(declaration.Options, "invalid query options: "+err.Error(), err)
		}
		query.Options = options
	}
	return query, nil
}

func (r *resolver) goal(owner *Object, declaration *syntax.Goal, variables map[string]*Variable) (*Goal, error) {
	goal := &Goal{Syntax: declaration}
	var scope cue.Value
	if owner != nil {
		scope = owner.Scope
	}
	if declaration.Receiver == nil {
		if builtinArity(declaration.Relation) >= 0 {
			goal.Builtin = declaration.Relation
		} else if owner != nil {
			goal.Relation = owner.Relations[declaration.Relation]
			goal.Receiver = &ObjectBinding{Object: owner, Scope: owner.Scope}
		}
	} else {
		binding, err := r.receiver(owner, declaration.Receiver)
		if err != nil {
			return nil, err
		}
		goal.Receiver = binding
		if binding.Parameter != nil {
			goal.Relation = binding.Parameter.Protocol.Relations[declaration.Relation]
		} else {
			goal.Relation = binding.Object.Relations[declaration.Relation]
		}
		if goal.Relation != nil && !goal.Relation.Public {
			return nil, errorAt(declaration, "relation "+declaration.Relation+" is private", nil)
		}
	}
	if goal.Relation == nil && goal.Builtin == "" {
		return nil, errorAt(declaration, "unknown relation "+declaration.Relation, nil)
	}
	arity := builtinArity(goal.Builtin)
	if goal.Relation != nil {
		arity = len(goal.Relation.Constraints)
	}
	if len(declaration.Args) != arity {
		return nil, errorAt(declaration, fmt.Sprintf("relation %s expects %d arguments, got %d", declaration.Relation, arity, len(declaration.Args)), nil)
	}
	for _, argument := range declaration.Args {
		term := Term{Syntax: argument}
		switch argument := argument.(type) {
		case *syntax.Variable:
			variable := variables[argument.Name]
			if variable == nil {
				variable = &Variable{Name: argument.Name}
				variables[argument.Name] = variable
			}
			term.Variable = variable
		case *syntax.CUEExpr:
			value, err := r.env.expression(argument, scope)
			if err != nil {
				return nil, err
			}
			term.Value = value
		}
		goal.Args = append(goal.Args, term)
	}
	if goal.Builtin == "field" && goal.Args[1].Variable == nil {
		if err := fieldPath(goal.Args[1].Value); err != nil {
			return nil, errorAt(goal.Args[1].Syntax, err.Error(), nil)
		}
	}
	return goal, nil
}

// fieldPath rejects a path known not to be a CUE path. Evaluation checks a
// path that is not yet concrete. IsConcrete is false for a default-bearing
// value, so String cannot select a default here.
func fieldPath(v cue.Value) error {
	if v.IncompleteKind()&cue.StringKind == 0 {
		return fmt.Errorf("field path must be a CUE string")
	}
	if !v.IsConcrete() {
		return nil
	}
	text, err := v.String()
	if err != nil {
		return fmt.Errorf("field path must be a CUE string: %v", err)
	}
	if err := cue.ParsePath(text).Err(); err != nil {
		return fmt.Errorf("invalid field path %q: %v", text, err)
	}
	return nil
}

func (r *resolver) receiver(owner *Object, ref *syntax.ObjectRef) (*ObjectBinding, error) {
	if owner != nil {
		for _, parameter := range owner.Parameters {
			if parameter.Syntax.Name == ref.Name {
				if parameter.Protocol == nil {
					return nil, errorAt(ref, "CUE-valued parameter "+ref.Name+" cannot receive goals", nil)
				}
				if ref.Instantiated {
					return nil, errorAt(ref, "object dependency "+ref.Name+" cannot be instantiated", nil)
				}
				return &ObjectBinding{Parameter: parameter}, nil
			}
		}
	}
	object := r.program.Objects[ref.Name]
	if object == nil {
		return nil, errorAt(ref, "unknown object "+ref.Name, nil)
	}
	if len(ref.Args) != len(object.Parameters) {
		return nil, errorAt(ref, fmt.Sprintf("object %s expects %d arguments, got %d", ref.Name, len(object.Parameters), len(ref.Args)), nil)
	}
	var scope cue.Value
	if owner != nil {
		scope = owner.Scope
	}
	return r.bindObject(object, ref.Args, owner, scope, ref)
}

func (r *resolver) bindObject(object *Object, terms []syntax.Term, owner *Object, callerScope cue.Value, anchor syntax.Node) (*ObjectBinding, error) {
	binding := &ObjectBinding{Object: object, Scope: object.Scope}
	for i, term := range terms {
		expr, ok := term.(*syntax.CUEExpr)
		if !ok {
			return nil, errorAt(term, "immutable object arguments cannot be logical variables", nil)
		}
		parameter := object.Parameters[i]
		argument := Argument{Syntax: expr}
		if parameter.Protocol != nil {
			dependency, err := r.objectExpression(expr, owner)
			if err != nil {
				return nil, err
			}
			var relations map[string]*Relation
			if dependency.Parameter != nil {
				relations = dependency.Parameter.Protocol.Relations
			} else {
				relations = dependency.Object.Relations
			}
			if err := conforms(relations, parameter.Protocol); err != nil {
				return nil, errorAt(expr, "object argument does not conform to "+parameter.Protocol.Syntax.Name+": "+err.Error(), err)
			}
			argument.Object = dependency
		} else {
			value, err := r.env.expression(expr, callerScope)
			if err != nil {
				return nil, err
			}
			binding.Scope = binding.Scope.FillPath(parameterPath(parameter.Syntax.Name), value)
		}
		binding.Args = append(binding.Args, argument)
	}
	// Validate the combined parameter scope so constraints relating multiple
	// parameters see all supplied values rather than prematurely failing.
	if err := binding.Scope.Validate(); err != nil {
		return nil, errorAt(anchor, "object arguments conflict with parameter constraints: "+err.Error(), err)
	}
	for i, parameter := range object.Parameters {
		if parameter.Protocol == nil {
			binding.Args[i].Value = binding.Scope.LookupPath(parameterPath(parameter.Syntax.Name))
		}
	}
	return binding, nil
}

func (r *resolver) objectExpression(expr *syntax.CUEExpr, owner *Object) (*ObjectBinding, error) {
	root := expr.Expr
	for {
		parenthesized, ok := root.(*ast.ParenExpr)
		if !ok {
			break
		}
		root = parenthesized.X
	}
	var name string
	var args []syntax.Term
	instantiated := false
	switch root := root.(type) {
	case *ast.Ident:
		name = root.Name
	case *ast.CallExpr:
		identifier, ok := root.Fun.(*ast.Ident)
		if !ok {
			return nil, errorAt(expr, "expected an object name or constructor", nil)
		}
		name = identifier.Name
		instantiated = true
		for _, argument := range root.Args {
			args = append(args, subexpression(expr, argument, r.program.Syntax))
		}
	default:
		return nil, errorAt(expr, "expected an object name or constructor", nil)
	}
	ref := &syntax.ObjectRef{Located: expr.Located, Name: name, Instantiated: instantiated, Args: args}
	return r.receiver(owner, ref)
}
