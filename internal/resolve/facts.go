package resolve

import (
	"fmt"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/token"
	"github.com/chazu/ewe/internal/syntax"
)

func (r *resolver) factSource(object *Object, declaration *syntax.FactSource) (*FactSource, error) {
	value, err := r.env.expression(declaration.Expr, object.Scope)
	if err != nil {
		return nil, err
	}
	source := &FactSource{Syntax: declaration, Value: value}
	facts, err := r.program.Facts(object, source, value, func() bool { return true })
	if err != nil {
		if cue.IsIncomplete(err) && parameterized(object, declaration.Expr) {
			return source, nil // evaluation repeats these checks in each instance
		}
		return nil, errorAt(declaration, "fact source: "+err.Error(), err)
	}
	counts := make(map[*Relation]int)
	for _, fact := range facts {
		counts[fact.Relation]++
		for i, value := range fact.Values {
			if err := compatible(fact.Relation.Constraints[i], value); err != nil {
				parameter := fact.Relation.Syntax.Parameters[i].Name
				return nil, errorAt(declaration, fmt.Sprintf("fact source: %s fact %d field %s conflicts with relation %s: %v", fact.Relation.Name, counts[fact.Relation], parameter, fact.Relation.Name, err), err)
			}
		}
	}
	return source, nil
}

func parameterized(object *Object, expr *syntax.CUEExpr) bool {
	names := freeNames(expr.Expr)
	for _, parameter := range object.Parameters {
		if parameter.Protocol == nil && names[parameter.Syntax.Name] {
			return true
		}
	}
	return false
}

// Facts reads value, a fact source compiled in some scope of object. Each
// field must name a relation of object and hold a list of structs whose
// regular fields are exactly that relation's parameters. Facts never selects a
// default. charge precedes each CUE inspection; once it returns false, Facts
// returns what it has read. Errors are shape faults; one caused by unresolved
// CUE satisfies cue.IsIncomplete.
func (p *Program) Facts(object *Object, source *FactSource, value cue.Value, charge func() bool) ([]Fact, error) {
	if !charge() {
		return nil, nil
	}
	if err := container(value, cue.StructKind, "a struct of relation fields"); err != nil {
		return nil, err
	}
	fields, err := value.Fields()
	if err != nil {
		return nil, err
	}
	var out []Fact
	for fields.Next() {
		name := fields.Selector().Unquoted()
		relation := object.Relations[name]
		if relation == nil {
			return nil, fmt.Errorf("field %s names no relation of object %s", name, object.Syntax.Name)
		}
		if !charge() {
			return out, nil
		}
		list := fields.Value()
		if err := container(list, cue.ListKind, "a list of facts"); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		items, err := list.List()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for index := 1; items.Next(); index++ {
			if !charge() {
				return out, nil
			}
			fact, err := p.fact(source, relation, items.Value())
			if err != nil {
				return nil, fmt.Errorf("%s fact %d: %w", name, index, err)
			}
			out = append(out, fact)
		}
	}
	return out, nil
}

func (p *Program) fact(source *FactSource, relation *Relation, element cue.Value) (Fact, error) {
	fact := Fact{Relation: relation, Span: p.factSpan(source, element.Pos())}
	if err := container(element, cue.StructKind, "a struct keyed by parameter names"); err != nil {
		return fact, err
	}
	fields, err := element.Fields()
	if err != nil {
		return fact, err
	}
	parameters := make(map[string]bool)
	for _, parameter := range relation.Syntax.Parameters {
		parameters[parameter.Name] = true
	}
	values := make(map[string]cue.Value)
	for fields.Next() {
		name := fields.Selector().Unquoted()
		if !parameters[name] {
			return fact, fmt.Errorf("unexpected field %s", name)
		}
		values[name] = fields.Value()
	}
	for _, parameter := range relation.Syntax.Parameters {
		value, ok := values[parameter.Name]
		if !ok {
			return fact, fmt.Errorf("missing field %s", parameter.Name)
		}
		fact.Values = append(fact.Values, value)
	}
	return fact, nil
}

// container guards List and Fields, both of which would select a default.
func container(v cue.Value, kind cue.Kind, want string) error {
	if err := v.Err(); err != nil {
		return err
	}
	if _, ok := v.Default(); ok {
		return fmt.Errorf("want %s, not a disjunction with a default", want)
	}
	if v.IncompleteKind() != kind {
		return fmt.Errorf("want %s, got %v", want, v.IncompleteKind())
	}
	return nil
}

// factSpan locates a loaded fact in its CUE file. Inline Ewe expressions are
// compiled from a virtual file, so those facts keep the member's span.
func (p *Program) factSpan(source *FactSource, pos token.Pos) syntax.Span {
	if !pos.IsValid() || pos.Filename() == p.environment.expressionPath() {
		return source.Syntax.Span
	}
	position := syntax.Position{Filename: pos.Filename(), Offset: pos.Offset(), Line: pos.Line(), Column: pos.Column()}
	return syntax.Span{Start: position, End: position}
}
