package engine

import (
	"fmt"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/internal/resolve"
	"github.com/chazu/ewe/internal/syntax"
)

func (e *evaluation) materialize(binding *resolve.ObjectBinding, caller *instance) (*instance, bool) {
	if !e.work(1) {
		return nil, false
	}
	if binding.Parameter != nil {
		if caller == nil || caller.deps[binding.Parameter] == nil {
			e.err = fmt.Errorf("unbound object dependency")
			return nil, false
		}
		return caller.deps[binding.Parameter], true
	}
	object := binding.Object
	scope := object.Scope
	deps := make(map[*resolve.Parameter]*instance)
	args := make([]cue.Value, len(object.Parameters))
	for i, parameter := range object.Parameters {
		argument := binding.Args[i]
		if parameter.Protocol != nil {
			dependency, ok := e.materialize(argument.Object, caller)
			if !ok {
				return nil, false
			}
			deps[parameter] = dependency
		} else {
			value, ok := e.expression(argument.Syntax, caller)
			if !ok || !e.work(1) {
				return nil, false
			}
			scope = scope.FillPath(parameterPath(parameter.Syntax.Name), value)
			if !e.checkContext() {
				return nil, false
			}
		}
	}
	if !e.work(1) {
		return nil, false
	}
	if err := scope.Validate(); err != nil {
		if e.checkContext() {
			e.err = fmt.Errorf("object parameters: %w", err)
		}
		return nil, false
	}
	for i, parameter := range object.Parameters {
		if parameter.Protocol == nil {
			args[i] = scope.LookupPath(parameterPath(parameter.Syntax.Name))
		}
	}
	for _, previous := range e.instances {
		if !e.work(1) {
			return nil, false
		}
		if previous.object != object {
			continue
		}
		same := true
		for i, parameter := range object.Parameters {
			if parameter.Protocol != nil {
				same = same && previous.deps[parameter] == deps[parameter]
			} else {
				same = same && e.same(previous.args[i], args[i])
			}
		}
		if same {
			return previous, true
		}
	}
	if !e.work(0) {
		return nil, false
	}
	i := &instance{id: fmt.Sprintf("%s@%d", object.Syntax.Name, len(e.instances)+1), object: object, scope: scope, deps: deps, args: args, exprs: make(map[*syntax.CUEExpr]cue.Value), facts: make(map[*resolve.FactSource][]resolve.Fact)}
	e.instances = append(e.instances, i)
	return i, true
}

func (e *evaluation) target(goal *resolve.Goal, current *instance) (*table, bool) {
	var object *instance
	if goal.Syntax.Receiver == nil && current != nil {
		object = current
	} else {
		var ok bool
		object, ok = e.materialize(goal.Receiver, current)
		if !ok {
			return nil, false
		}
	}
	for _, table := range e.tables {
		if !e.work(1) {
			return nil, false
		}
		if table.instance == object && table.relation.Name == goal.Relation.Name {
			return table, true
		}
	}
	relation := object.object.Relations[goal.Relation.Name]
	t := &table{instance: object, relation: relation}
	for index := range relation.Constraints {
		v, ok := e.expression(relation.Syntax.Parameters[index].Constraint, object)
		if !ok {
			return nil, false
		}
		t.domains = append(t.domains, v)
	}
	e.tables = append(e.tables, t)
	return t, true
}
