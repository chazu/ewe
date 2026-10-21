package engine

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/internal/resolve"
	"github.com/chazu/ewe/internal/syntax"
)

// Evaluate computes a demand-driven positive fixed point. Public CUE operations
// are synchronous: context cancellation is observed at their boundaries. The
// CLI adds a killable process boundary for interruption inside such operations.
func Evaluate(ctx context.Context, program *resolve.Program, query *resolve.Query, options Options) (Result, error) {
	if program == nil || query == nil || options.WorkLimit < 0 || options.TimeLimit <= 0 {
		return Result{}, fmt.Errorf("invalid evaluation input or budget")
	}
	ctx, cancel := context.WithTimeout(ctx, options.TimeLimit)
	defer cancel()
	e := &evaluation{ctx: ctx, program: program, query: query, options: options, nodeKeys: make(map[string]*ProofNode)}
	e.result = Result{Search: "complete", Answers: []Answer{}, Rejected: make(map[string]int)}
	if !e.work(1) {
		return e.result, nil
	}
	if err := Validate(program); err != nil {
		return e.result, err
	}
	e.top = program.Context.CompileString("_")
	for name := range query.Variables {
		e.rootNames = append(e.rootNames, name)
	}
	sort.Strings(e.rootNames)
	if query.Goal.Builtin != "" {
		s := e.state(query.Variables)
		if e.builtin(query.Goal, nil, s) {
			e.publishState(s, s.children)
		}
	} else if root, ok := e.target(query.Goal, nil); ok {
		e.root = root
		for e.work(1) {
			before := e.answerCount()
			tablesBefore := len(e.tables)
			// Newly discovered tables join this work list without recursively
			// expanding goals. Subsequent rounds consume newly derived answers.
			for i := 0; i < len(e.tables) && e.work(0); i++ {
				e.expand(e.tables[i])
			}
			if before == e.answerCount() && tablesBefore == len(e.tables) {
				break
			}
		}
	}
	e.result.Tables = len(e.tables)
	roots := make([]string, 0, len(e.result.Answers))
	for _, answer := range e.result.Answers {
		roots = append(roots, answer.Proof)
	}
	// Finishing an interrupted result only copies already-established evidence;
	// it performs no new logical or CUE constraint work.
	e.result.Graph = e.graph(roots)
	if e.err != nil {
		e.result.Search = "error"
	}
	return e.result, e.err
}

func (e *evaluation) answerCount() int {
	n := 0
	for _, table := range e.tables {
		n += len(table.answers)
	}
	return n
}

func (e *evaluation) expand(table *table) {
	for _, clause := range table.instance.object.Clauses {
		if clause.Head.Relation.Name != table.relation.Name || !e.work(1) {
			continue
		}
		initial := e.state(clause.Variables)
		valid := true
		for i, term := range clause.Head.Args {
			if !e.bind(initial, term, table.instance, table.domains[i]) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		rows := []*state{initial}
		for _, goal := range clause.Body {
			var next []*state
			for _, row := range rows {
				if !e.work(1) {
					return
				}
				if goal.Builtin != "" {
					branch := row.clone()
					if e.builtin(goal, table.instance, branch) {
						next = append(next, branch)
					}
					continue
				}
				source, ok := e.target(goal, table.instance)
				if !ok {
					return
				}
				// Take a stable slice: the table can be this rule's own table.
				for _, answer := range slices.Clone(source.answers) {
					if !e.work(1) {
						return
					}
					branch := row.clone()
					if e.match(branch, goal, table.instance, answer.tuple) {
						branch.children = append(branch.children, answer.proof)
						next = append(next, branch)
					}
				}
			}
			rows = next
			if len(rows) == 0 {
				break
			}
		}
		for _, row := range rows {
			value, ok := e.tuple(row, clause.Head.Args, table.instance)
			if !ok {
				return
			}
			// A repeated variable in a body may have narrowed a head variable.
			// Recheck each output against the declared relation's CUE domain.
			for i := range value.values {
				value.values[i], ok = e.unify(value.values[i], table.domains[i])
				if !ok {
					break
				}
			}
			if !ok {
				continue
			}
			kind := "fact"
			if clause.Syntax.Rule {
				kind = "rule"
			}
			if !e.emit(table, kind, clause.Syntax.Span, value, row.children) {
				return
			}
		}
	}
	for _, source := range table.instance.object.FactSources {
		facts, ok := e.facts(source, table.instance)
		if !ok {
			return
		}
		for _, fact := range facts {
			if fact.Relation.Name != table.relation.Name || !e.work(1) {
				continue
			}
			value, valid := tuple{}, true
			for i, v := range fact.Values {
				if v, valid = e.unify(v, table.domains[i]); !valid {
					break
				}
				value.values = append(value.values, v)
				value.groups = append(value.groups, i)
			}
			if valid && !e.emit(table, "fact", fact.Span, value, nil) {
				return
			}
		}
	}
}

func (e *evaluation) emit(table *table, kind string, span syntax.Span, value tuple, children []string) bool {
	inputs, ok := e.texts(value.values)
	if !ok {
		return false
	}
	if proof := e.proof(kind, table.instance.id, table.relation.Name, span, inputs, children); proof != "" {
		e.add(table, value, proof, inputs)
	}
	return true
}

// facts reads a fact source once per instance. Shape faults are evaluator
// errors; a value conflicting with a relation domain is rejected per fact.
// CUE exports a value derived inside a comprehension, once unified with
// another, through references to the comprehension's unbound variables, so
// each loaded value is rebuilt from its own exported syntax first.
func (e *evaluation) facts(source *resolve.FactSource, current *instance) ([]resolve.Fact, bool) {
	if facts, ok := current.facts[source]; ok {
		return facts, true
	}
	value, ok := e.expression(source.Syntax.Expr, current)
	if !ok {
		return nil, false
	}
	facts, err := e.program.Facts(current.object, source, value, func() bool { return e.work(1) })
	if !e.work(0) {
		return nil, false
	}
	if err != nil {
		e.err = &resolve.Error{Span: source.Syntax.Span, Message: "fact source in " + current.id + ": " + err.Error(), Cause: err}
		return nil, false
	}
	for _, fact := range facts {
		for i, value := range fact.Values {
			if fact.Values[i], ok = e.normalize(value); !ok {
				return nil, false
			}
		}
	}
	current.facts[source] = facts
	return facts, true
}

func (e *evaluation) add(table *table, value tuple, proof string, inputs []string) {
	if !e.work(1) {
		return
	}
	for _, previous := range table.answers {
		if e.sameTuple(previous.tuple, value) {
			node := e.node(previous.proof)
			if !slices.Contains(node.Children, proof) {
				node.Children = append(node.Children, proof)
			}
			return
		}
	}
	if !e.work(0) {
		return
	}
	inputs = append(slices.Clone(inputs), fmt.Sprintf("equal-groups: %v", value.groups))
	id := e.proof("answer", table.instance.id, table.relation.Name, table.relation.Syntax.Span, inputs, []string{proof})
	if id == "" {
		return
	}
	answer := &answer{tuple: value, proof: id}
	table.answers = append(table.answers, answer)
	if table == e.root {
		s := e.state(e.query.Variables)
		if e.match(s, e.query.Goal, nil, value) {
			e.publishState(s, []string{id})
		}
	}
}

func (e *evaluation) builtin(goal *resolve.Goal, current *instance, s *state) bool {
	input, ok := e.value(s, goal.Args[0], current)
	if !ok {
		return false
	}
	requirement, ok := e.value(s, goal.Args[1], current)
	if !ok {
		return false
	}
	values := []cue.Value{input, requirement}
	switch goal.Builtin {
	case "entails":
		// Export/rebuild through public AST APIs materializes lazy field arcs
		// before low-level subsumption, without finalizing or selecting defaults.
		input, ok = e.normalize(input)
		if !ok {
			return false
		}
		requirement, ok = e.normalize(requirement)
		if !ok {
			return false
		}
		if !e.work(1) {
			return false
		}
		comparison := []cue.Option{cue.Raw()}
		// Final subsumption assumes closedness. Only use that profile when the
		// source already proves closedness and contains no defaults. Raw alone
		// cannot stop that profile from selecting a nested default.
		if input.IsClosed() && !e.hasDefaults(input) {
			comparison = append(comparison, cue.Final())
		}
		err := requirement.Subsume(input, comparison...)
		if !e.checkContext() {
			return false
		}
		if err != nil {
			e.result.Rejected["not_entailed"]++
			return false
		}
	case "refine":
		value, ok := e.unify(input, requirement)
		if !ok || !e.bind(s, goal.Args[2], current, value) {
			return false
		}
		values = append(values, value)
	case "field":
		path, ok := e.fieldPath(requirement)
		if !ok || !e.work(1) {
			return false
		}
		// LookupPath reports optional, pattern-only, and open-struct fields as
		// absent, and does not choose a disjunct of the record.
		value := input.LookupPath(path)
		if !e.checkContext() {
			return false
		}
		if !value.Exists() {
			e.result.Rejected["field_absent"]++
			return false
		}
		if !e.bind(s, goal.Args[2], current, value) {
			return false
		}
		values = append(values, value)
	case "less":
		// CUE's < would select a default, so admit only values whose Kind is
		// concrete. CUE itself rejects kinds it cannot order, or that differ.
		if input.Kind() == cue.BottomKind || requirement.Kind() == cue.BottomKind {
			e.result.Rejected["not_comparable"]++
			return false
		}
		if !e.work(2) {
			return false
		}
		pair := e.top.FillPath(cue.MakePath(cue.Str("a")), input).FillPath(cue.MakePath(cue.Str("b")), requirement)
		less, err := e.program.Context.CompileString("a < b", cue.Scope(pair)).Bool()
		if !e.checkContext() {
			return false
		}
		if err != nil {
			e.result.Rejected["not_comparable"]++
			return false
		}
		if !less {
			e.result.Rejected["not_less"]++
			return false
		}
	default:
		e.err = fmt.Errorf("unknown builtin %s", goal.Builtin)
		return false
	}
	inputs, ok := e.texts(values)
	if !ok {
		return false
	}
	object := ""
	if current != nil {
		object = current.id
	}
	id := e.proof(goal.Builtin, object, "", goal.Syntax.Span, inputs, s.children)
	if id == "" {
		return false
	}
	s.children = append(s.children, id)
	return true
}

// Kind is BottomKind for a non-concrete or default-bearing value, so String
// cannot select a default here.
func (e *evaluation) fieldPath(v cue.Value) (cue.Path, bool) {
	if v.Kind() == cue.StringKind {
		text, _ := v.String()
		if path := cue.ParsePath(text); path.Err() == nil {
			return path, true
		}
	}
	if e.work(0) {
		e.result.Rejected["field_path"]++
	}
	return cue.Path{}, false
}

func (e *evaluation) publishState(s *state, children []string) {
	args := make([]resolve.Term, 0, len(e.rootNames))
	for _, name := range e.rootNames {
		args = append(args, resolve.Term{Variable: e.query.Variables[name]})
	}
	value, ok := e.tuple(s, args, nil)
	if !ok {
		return
	}
	for i, previous := range e.rootRows {
		if e.sameTuple(previous, value) {
			node := e.node(e.result.Answers[i].Proof)
			for _, child := range children {
				if !slices.Contains(node.Children, child) {
					node.Children = append(node.Children, child)
				}
			}
			return
		}
	}
	texts, ok := e.texts(value.values)
	if !ok {
		return
	}
	proof := e.proof("query", "", e.query.Syntax.Goal.Relation, e.query.Syntax.Span, texts, children)
	if proof == "" {
		return
	}
	answer := Answer{Values: make(map[string]cue.Value), Bindings: make(map[string]string), Display: make(map[string]string), Proof: proof}
	for i, name := range e.rootNames {
		if !e.work(1) {
			return
		}
		answer.Values[name] = value.values[i]
		answer.Bindings[name] = texts[i]
		// CUE's public formatter gives an evaluated view without the + flag
		// that selects defaults. Bindings retains the full exported syntax.
		answer.Display[name] = fmt.Sprintf("%v", value.values[i])
		if !e.checkContext() {
			return
		}
	}
	for i, group := range value.groups {
		if i != group {
			continue
		}
		var equal []string
		for j, other := range value.groups {
			if other == group {
				equal = append(equal, e.rootNames[j])
			}
		}
		if len(equal) > 1 {
			answer.Equalities = append(answer.Equalities, equal)
		}
	}
	e.rootRows = append(e.rootRows, value)
	e.result.Answers = append(e.result.Answers, answer)
	if e.options.Notify != nil {
		if !e.work(1) {
			return
		}
		if err := e.options.Notify(answer, e.graph([]string{proof}), e.result.Work); err != nil {
			e.err = err
		}
		e.checkContext()
	}
}

// Validate conservatively rejects constructors in recursive rule clauses.
// Logical variables are whole terms, so this grammar cannot build deeper CUE
// structures from logical variables. Budgets still cover non-total CUE work.
func Validate(program *resolve.Program) error {
	graph := make(map[string][]string)
	targets := func(owner *resolve.Object, goal *resolve.Goal) []string {
		if goal.Builtin != "" {
			return nil
		}
		if goal.Syntax.Receiver == nil {
			return []string{owner.Syntax.Name + "." + goal.Relation.Name}
		}
		if goal.Receiver.Parameter == nil {
			return []string{goal.Receiver.Object.Syntax.Name + "." + goal.Relation.Name}
		}
		var out []string
		for _, object := range program.Objects {
			if relation := object.Relations[goal.Relation.Name]; relation != nil && relation.Public {
				out = append(out, object.Syntax.Name+"."+relation.Name)
			}
		}
		return out
	}
	for _, object := range program.Objects {
		for _, clause := range object.Clauses {
			from := object.Syntax.Name + "." + clause.Head.Relation.Name
			for _, goal := range clause.Body {
				graph[from] = append(graph[from], targets(object, goal)...)
			}
		}
	}
	reaches := func(start, wanted string) bool {
		queue := []string{start}
		seen := make(map[string]bool)
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			if n == wanted {
				return true
			}
			if !seen[n] {
				seen[n] = true
				queue = append(queue, graph[n]...)
			}
		}
		return false
	}
	for _, object := range program.Objects {
		for _, clause := range object.Clauses {
			from := object.Syntax.Name + "." + clause.Head.Relation.Name
			recursive := false
			for _, target := range graph[from] {
				recursive = recursive || reaches(target, from)
			}
			if recursive {
				for _, goal := range clause.Body {
					if ref := goal.Syntax.Receiver; ref != nil && ref.Instantiated {
						return &resolve.Error{Span: ref.Span, Message: "object constructors are not allowed in recursive rule clauses"}
					}
				}
			}
		}
	}
	return nil
}
