package engine

import (
	"slices"
	"sort"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/internal/resolve"
	"github.com/chazu/ewe/internal/syntax"
)

type state struct {
	index    map[*resolve.Variable]int
	parent   []int
	domains  []cue.Value
	children []string
}

func (e *evaluation) state(variables map[string]*resolve.Variable) *state {
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	sort.Strings(names)
	s := &state{index: make(map[*resolve.Variable]int)}
	for i, name := range names {
		s.index[variables[name]] = i
		s.parent = append(s.parent, i)
		s.domains = append(s.domains, e.top)
	}
	return s
}

func (s *state) clone() *state {
	return &state{index: s.index, parent: slices.Clone(s.parent), domains: slices.Clone(s.domains), children: slices.Clone(s.children)}
}

func (s *state) root(i int) int {
	for s.parent[i] != i {
		i = s.parent[i]
	}
	return i
}

func (e *evaluation) value(s *state, term resolve.Term, current *instance) (cue.Value, bool) {
	if term.Variable != nil {
		return s.domains[s.root(s.index[term.Variable])], true
	}
	return e.expression(term.Syntax.(*syntax.CUEExpr), current)
}

func (e *evaluation) bind(s *state, term resolve.Term, current *instance, value cue.Value) bool {
	old, ok := e.value(s, term, current)
	if !ok {
		return false
	}
	merged, ok := e.unify(old, value)
	if ok && term.Variable != nil {
		s.domains[s.root(s.index[term.Variable])] = merged
	}
	return ok
}

func (e *evaluation) equate(s *state, a, b resolve.Term, current *instance) bool {
	av, ok := e.value(s, a, current)
	if !ok {
		return false
	}
	bv, ok := e.value(s, b, current)
	if !ok {
		return false
	}
	v, ok := e.unify(av, bv)
	if !ok {
		return false
	}
	if a.Variable != nil && b.Variable != nil {
		ai, bi := s.root(s.index[a.Variable]), s.root(s.index[b.Variable])
		s.parent[bi] = ai
		s.domains[ai] = v
	} else if a.Variable != nil {
		s.domains[s.root(s.index[a.Variable])] = v
	} else if b.Variable != nil {
		s.domains[s.root(s.index[b.Variable])] = v
	}
	return true
}

func (e *evaluation) match(s *state, goal *resolve.Goal, current *instance, answer tuple) bool {
	groups := make(map[int]cue.Value)
	variables := make(map[int][]resolve.Term)
	for i, term := range goal.Args {
		if !e.bind(s, term, current, answer.values[i]) {
			return false
		}
		value, ok := e.value(s, term, current)
		if !ok {
			return false
		}
		group := answer.groups[i]
		if previous, exists := groups[group]; exists {
			value, ok = e.unify(previous, value)
			if !ok {
				return false
			}
		}
		groups[group] = value
		if term.Variable != nil {
			variables[group] = append(variables[group], term)
		}
	}
	for group, terms := range variables {
		for i, term := range terms {
			if !e.bind(s, term, current, groups[group]) {
				return false
			}
			if i > 0 && !e.equate(s, terms[0], term, current) {
				return false
			}
		}
	}
	return true
}

func (e *evaluation) tuple(s *state, args []resolve.Term, current *instance) (tuple, bool) {
	t := tuple{}
	groups := make(map[int]int)
	for i, term := range args {
		v, ok := e.value(s, term, current)
		if !ok {
			return t, false
		}
		t.values = append(t.values, v)
		group := i
		if term.Variable != nil && !e.scalar(v) {
			root := s.root(s.index[term.Variable])
			if previous, ok := groups[root]; ok {
				group = previous
			} else {
				groups[root] = i
			}
		}
		t.groups = append(t.groups, group)
	}
	return t, e.work(0)
}
