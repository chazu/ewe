package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"github.com/chazu/ewe/internal/syntax"
)

func (e *evaluation) work(n int64) bool {
	if e.err != nil || e.result.Reason == "work_limit" || e.result.Reason == "cancelled" || e.result.Reason == "time_limit" {
		return false
	}
	if !e.checkContext() {
		return false
	}
	if n > e.options.WorkLimit-e.result.Work {
		e.result.Search, e.result.Reason = "incomplete", "work_limit"
		return false
	}
	e.result.Work += n
	return true
}

func (e *evaluation) checkContext() bool {
	if err := e.ctx.Err(); err != nil {
		e.result.Search, e.result.Reason = "incomplete", "cancelled"
		if err == context.DeadlineExceeded {
			e.result.Reason = "time_limit"
		}
		return false
	}
	return true
}

func (e *evaluation) unify(a, b cue.Value) (cue.Value, bool) {
	if !e.work(1) {
		return cue.Value{}, false
	}
	v := a.Unify(b)
	if !e.work(1) {
		return cue.Value{}, false
	}
	err := v.Validate()
	if !e.checkContext() {
		return cue.Value{}, false
	}
	if err != nil {
		if cue.IsIncomplete(err) {
			e.result.Search, e.result.Reason = "incomplete", "constraint_incomplete"
		} else {
			e.result.Rejected["constraint_conflict"]++
		}
		return cue.Value{}, false
	}
	return v, true
}

func (e *evaluation) same(a, b cue.Value) bool {
	if a == b {
		return true
	}
	if !e.work(1) {
		return false
	}
	err := a.Subsume(b, cue.Raw())
	if !e.checkContext() || !e.work(1) {
		return false
	}
	if err == nil {
		err = b.Subsume(a, cue.Raw())
		if e.checkContext() && err == nil {
			return true
		}
	}
	// Public subsumption is deliberately conservative and can report inexact
	// comparisons even for the same partial struct. Identical self-contained
	// CUE syntax is a second, conservative equality proof; never select defaults.
	at, ok := e.render(a)
	if !ok {
		return false
	}
	bt, ok := e.render(b)
	return ok && at == bt
}

func (e *evaluation) sameTuple(a, b tuple) bool {
	if len(a.values) != len(b.values) {
		return false
	}
	for i := range a.values {
		if a.groups[i] != b.groups[i] || !e.same(a.values[i], b.values[i]) {
			return false
		}
	}
	return true
}

func (e *evaluation) render(v cue.Value) (string, bool) {
	if !e.work(1) {
		return "", false
	}
	node := v.Syntax(cue.All(), cue.InlineImports(true))
	if !e.checkContext() || !e.work(1) {
		return "", false
	}
	b, err := format.Node(node)
	if !e.checkContext() {
		return "", false
	}
	if err != nil {
		e.err = fmt.Errorf("format CUE answer: %w", err)
		return "", false
	}
	// Charge serialized size as well as public CUE API calls.
	if !e.work(int64(len(b) / 256)) {
		return "", false
	}
	return string(b), true
}

func (e *evaluation) texts(values []cue.Value) ([]string, bool) {
	out := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := e.render(value)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

func (e *evaluation) normalize(v cue.Value) (cue.Value, bool) {
	if !e.work(1) {
		return cue.Value{}, false
	}
	node := v.Syntax(cue.All(), cue.InlineImports(true))
	if !e.checkContext() || !e.work(1) {
		return cue.Value{}, false
	}
	normalized, err := e.program.BuildDescription(node)
	if !e.checkContext() || !e.work(1) {
		return cue.Value{}, false
	}
	if err != nil {
		e.err = fmt.Errorf("normalize CUE description: %w", err)
		return cue.Value{}, false
	}
	return normalized, true
}

// The public Final subsumption profile may select nested defaults even with
// Raw. Never use it when a default is present, or when traversal is uncertain.
// Inspecting Default's boolean does not adopt its selected value.
func (e *evaluation) hasDefaults(v cue.Value) bool {
	queue := []cue.Value{v}
	seen := make(map[cue.Value]bool)
	for len(queue) > 0 {
		value := queue[0]
		queue = queue[1:]
		if seen[value] {
			continue
		}
		seen[value] = true
		if len(seen) > 1024 || !e.work(1) {
			return true
		}
		if _, preferred := value.Default(); preferred {
			return true
		}
		switch value.IncompleteKind() {
		case cue.StructKind:
			fields, err := value.Fields(cue.All(), cue.Patterns(true))
			if err != nil {
				return true
			}
			for fields.Next() {
				queue = append(queue, fields.Value())
			}
		case cue.ListKind:
			items, err := value.List()
			if err != nil {
				return true
			}
			for items.Next() {
				queue = append(queue, items.Value())
			}
		}
		if !e.checkContext() {
			return true
		}
	}
	return false
}

func (e *evaluation) expression(expr *syntax.CUEExpr, current *instance) (cue.Value, bool) {
	if current == nil {
		v, ok := e.program.Expressions[expr]
		if !ok {
			e.err = fmt.Errorf("expression is absent from the resolved snapshot")
		}
		return v, ok
	}
	if v, ok := current.exprs[expr]; ok {
		return v, true
	}
	if !e.work(1 + int64(len(expr.Text)/256)) {
		return cue.Value{}, false
	}
	v, err := e.program.Compile(expr, current.scope)
	if !e.checkContext() {
		return cue.Value{}, false
	}
	if err != nil {
		e.err = err // evaluator faults are not branch conflicts
		return cue.Value{}, false
	}
	current.exprs[expr] = v
	return v, true
}

func parameterPath(name string) cue.Path {
	if strings.HasPrefix(name, "_") {
		return cue.MakePath(cue.Hid(name, "_"))
	}
	if strings.HasPrefix(name, "#") {
		return cue.MakePath(cue.Def(name))
	}
	return cue.MakePath(cue.Str(name))
}

// Whole-variable equality is redundant only for an actual scalar literal.
// Do not use Concrete or Final here: those would select defaults.
func (e *evaluation) scalar(v cue.Value) bool {
	if !e.work(1) {
		return false
	}
	n := v.Syntax(cue.InlineImports(true))
	if !e.checkContext() {
		return false
	}
	_, ok := n.(*ast.BasicLit)
	if ident, yes := n.(*ast.Ident); yes {
		ok = ident.Name == "true" || ident.Name == "false" || ident.Name == "null"
	}
	return ok
}

func key(parts ...any) string {
	b, _ := json.Marshal(parts)
	return string(b)
}
