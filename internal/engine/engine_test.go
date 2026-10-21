package engine_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/load"
	"github.com/chazu/ewe/internal/engine"
	"github.com/chazu/ewe/internal/parser"
	"github.com/chazu/ewe/internal/resolve"
)

func program(t *testing.T, source string) *resolve.Program {
	t.Helper()
	f, err := parser.Parse("example.ewe", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	p, err := resolve.Resolve(f, &load.Config{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func evaluate(t *testing.T, p *resolve.Program, index int) engine.Result {
	t.Helper()
	r, err := engine.Evaluate(context.Background(), p, p.Queries[index], engine.QueryOptions(p.Queries[index]))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func stringsFor(t *testing.T, r engine.Result, name string) []string {
	t.Helper()
	var out []string
	for _, answer := range r.Answers {
		value, err := answer.Values[name].String()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func TestMilestone(t *testing.T) {
	filename, _ := filepath.Abs("../../lang-examples/first-milestone.ewe")
	source, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.Parse(filename, source)
	if err != nil {
		t.Fatal(err)
	}
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Validate(p); err != nil {
		t.Fatal(err)
	}
	results := make([]engine.Result, len(p.Queries))
	for i := range results {
		results[i] = evaluate(t, p, i)
		if i < 5 && results[i].Search != "complete" {
			t.Fatalf("query %d incomplete: %+v", i+1, results[i])
		}
	}
	if got := strings.Join(stringsFor(t, results[0], "dependency"), ","); got != "database,ledger" {
		t.Fatalf("recursive closure: %s", got)
	}
	if got := strings.Join(stringsFor(t, results[1], "id"), ","); got != "billing,database" {
		t.Fatalf("production evidence: %s", got)
	}
	if len(results[2].Answers) != 1 {
		t.Fatalf("proposal count: %d", len(results[2].Answers))
	}
	description := results[2].Answers[0].Values["description"]
	if env, err := description.LookupPath(cue.ParsePath("environment")).String(); err != nil || env != "production" {
		t.Fatalf("proposal environment: %s, %v", env, err)
	}
	if _, err := description.LookupPath(cue.ParsePath("replicas")).Int64(); err == nil {
		t.Fatal("partial proposal was concretized")
	}
	if err := description.Unify(p.Context.CompileString("{replicas: 1}")).Validate(); err == nil {
		t.Fatal("proposal lost its replica constraint")
	}
	if got := strings.Join(stringsFor(t, results[3], "id"), ","); got != "billing,database,ledger" || results[3].Rejected["constraint_conflict"] == 0 {
		t.Fatalf("alternative branches: %s, %+v", got, results[3].Rejected)
	}
	if len(results[4].Answers) != 0 {
		t.Fatal("a proposal became evidence about the observed snapshot")
	}
	if results[5].Search != "incomplete" || results[5].Reason != "work_limit" {
		t.Fatalf("limited search: %+v", results[5])
	}
	for i, result := range results[:5] {
		for _, answer := range result.Answers {
			if answer.Proof == "" || len(result.Graph) == 0 {
				t.Fatalf("query %d lost its explanation", i+1)
			}
		}
		assertGraph(t, result.Graph)
	}
	ledger := p.Objects["observed"].Clauses[1].Head.Args[1].Value
	if _, err := ledger.LookupPath(cue.ParsePath("environment")).String(); err == nil {
		t.Fatal("evaluation mutated a source fact")
	}
}

func assertGraph(t *testing.T, graph []engine.ProofNode) {
	t.Helper()
	nodes := make(map[string]bool)
	for _, node := range graph {
		if node.Span.Start.Filename == "" {
			t.Fatal("explanation lost original source location")
		}
		nodes[node.ID] = true
	}
	for _, node := range graph {
		for _, child := range node.Children {
			if !nodes[child] {
				t.Fatalf("dangling proof edge %s -> %s", node.ID, child)
			}
		}
	}
}

func TestLeftRecursionAndAlternativeProofs(t *testing.T) {
	p := program(t, `object graph {
    relation edge(a: string, b: string)
    public relation reach(a: string, b: string)
    edge("a", "b"); edge("a", "c"); edge("b", "d"); edge("c", "d"); edge("d", "a")
    reach(?a, ?b) if { reach(?a, ?mid); edge(?mid, ?b) }
    reach(?a, ?b) if { edge(?a, ?b) }
}
ask graph.reach("a", ?b)
`)
	r := evaluate(t, p, 0)
	if got := strings.Join(stringsFor(t, r, "b"), ","); got != "a,b,c,d" || r.Search != "complete" {
		t.Fatalf("left recursion failed: %s, %s", got, r.Search)
	}
	assertGraph(t, r.Graph)
	alternatives := false
	for _, node := range r.Graph {
		if node.Kind == "answer" && len(node.Children) > 1 {
			alternatives = true
		}
	}
	if !alternatives {
		t.Fatal("alternative derivations were discarded")
	}
}

func TestWholeVariableEquality(t *testing.T) {
	p := program(t, `object equality {
    public relation same(a: int, b: int, c: int)
    same(?x, ?x, ?x)
}
ask equality.same(?a, ?b, ?c)
ask equality.same(1, 2, 1)
ask equality.same(1|2, 2|3, 1|3)
ask equality.same(?a, 3, ?c)
`)
	r := evaluate(t, p, 0)
	if len(r.Answers) != 1 || len(r.Answers[0].Equalities) != 1 || strings.Join(r.Answers[0].Equalities[0], ",") != "a,b,c" {
		t.Fatalf("symbolic equality lost: %+v", r.Answers)
	}
	for _, index := range []int{1, 2} {
		if r := evaluate(t, p, index); r.Search != "complete" || len(r.Answers) != 0 {
			t.Fatalf("contradictory equal values accepted: %+v", r)
		}
	}
	r = evaluate(t, p, 3)
	for _, name := range []string{"a", "c"} {
		if value, err := r.Answers[0].Values[name].Int64(); err != nil || value != 3 {
			t.Fatalf("equality did not propagate: %d, %v", value, err)
		}
	}
}

func TestDefaultsAndFieldPresenceAreNotEvidence(t *testing.T) {
	p := program(t, `object observed {
    relation data(v: _)
    public relation established()
    data(cue {environment: *"production" | "dev", approval?: true})
    data(close({environment: *"production" | "dev", approval?: true}))
    data(close({approval?: true}))
    established() if { data(?v); entails(?v, cue {environment: "production"}) }
    established() if { data(?v); entails(?v, cue {approval!: true}) }
}
ask observed.established()
ask entails(cue {replicas: int & >=2}, cue {replicas: int & >=1})
`)
	if r := evaluate(t, p, 0); r.Search != "complete" || len(r.Answers) != 0 {
		t.Fatalf("defaults or optional fields became evidence: %+v", r)
	}
	if r := evaluate(t, p, 1); r.Search != "complete" || len(r.Answers) != 1 {
		t.Fatalf("non-concrete entailment failed: %+v", r)
	}
}

func TestDisplayPreservesDefaultsAndExactSyntax(t *testing.T) {
	p := program(t, `object data { public relation value(v: _); value(cue {field: *1 | 2, optional?: bool}) }
ask data.value(?v)
`)
	r := evaluate(t, p, 0)
	if len(r.Answers) != 1 || !strings.Contains(r.Answers[0].Display["v"], "*1 | 2") || !strings.Contains(r.Answers[0].Bindings["v"], "optional?") {
		t.Fatalf("default or residual optional constraint was dropped: %+v", r.Answers)
	}
}

func TestParameterizedInstancesAndSnapshots(t *testing.T) {
	p := program(t, `protocol P { relation value(v: int) }
object data(value: int) implements P { value(value) }
object forward(source: P) implements P { value(?v) if { source.value(?v) } }
object compare {
    public relation pair(a: int, b: int)
    pair(?a, ?b) if { forward(data(1)).value(?a); forward(data(2)).value(?b) }
}
ask compare.pair(?a, ?b)
ask forward(forward(data(3))).value(?v)
`)
	r := evaluate(t, p, 0)
	if len(r.Answers) != 1 {
		t.Fatalf("instance count: %+v", r)
	}
	for name, want := range map[string]int64{"a": 1, "b": 2} {
		if value, err := r.Answers[0].Values[name].Int64(); err != nil || value != want {
			t.Fatalf("instance parameters crossed: %s=%d, %v", name, value, err)
		}
	}
	r = evaluate(t, p, 1)
	if value, err := r.Answers[0].Values["v"].Int64(); err != nil || value != 3 {
		t.Fatalf("nested dependency forwarding failed: %d, %v", value, err)
	}
}

func TestBudgetAndCancellationPreserveAnswers(t *testing.T) {
	var source strings.Builder
	source.WriteString("object data { public relation value(v: int)\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&source, "value(%d)\n", i)
	}
	source.WriteString("}\nask data.value(?v)")
	p := program(t, source.String())
	options := engine.QueryOptions(p.Queries[0])
	options.WorkLimit = 600
	r, err := engine.Evaluate(context.Background(), p, p.Queries[0], options)
	if err != nil || r.Search != "incomplete" || r.Reason != "work_limit" || len(r.Answers) == 0 || len(r.Answers) >= 100 {
		t.Fatalf("budgeted partial answers: count=%d search=%s reason=%s error=%v", len(r.Answers), r.Search, r.Reason, err)
	}
	assertGraph(t, r.Graph)
	ctx, cancel := context.WithCancel(context.Background())
	options = engine.QueryOptions(p.Queries[0])
	options.Notify = func(answer engine.Answer, graph []engine.ProofNode, work int64) error {
		assertGraph(t, graph)
		cancel()
		return nil
	}
	r, err = engine.Evaluate(ctx, p, p.Queries[0], options)
	if err != nil || r.Search != "incomplete" || r.Reason != "cancelled" || len(r.Answers) != 1 {
		t.Fatalf("cancelled partial answers: %+v, %v", r, err)
	}
	options.Notify = nil
	r, err = engine.Evaluate(ctx, p, p.Queries[0], options)
	if err != nil || r.Reason != "cancelled" || len(r.Answers) != 0 {
		t.Fatalf("pre-cancelled query: %+v, %v", r, err)
	}
	options.WorkLimit = 0
	r, err = engine.Evaluate(context.Background(), p, p.Queries[0], options)
	if err != nil || r.Reason != "work_limit" || len(r.Answers) != 0 {
		t.Fatalf("zero budget query: %+v, %v", r, err)
	}
}

func TestRuntimeFaultIsNotAConstraintConflict(t *testing.T) {
	p := program(t, `object divide(n: number) {
    public relation value(v: number)
    value(10 / n)
}
ask divide(0).value(?v)
`)
	r, err := engine.Evaluate(context.Background(), p, p.Queries[0], engine.QueryOptions(p.Queries[0]))
	if err == nil || !strings.Contains(err.Error(), "division by zero") || r.Search != "error" {
		t.Fatalf("runtime fault reported as a branch rejection: %+v, %v", r, err)
	}
}

func TestRecursiveConstructionIsRejected(t *testing.T) {
	p := program(t, `object grow(n: int) {
    public relation value(v: int)
    value(n)
    value(?v) if { grow(n+1).value(?v) }
}

ask grow(0).value(?v)
`)
	if err := engine.Validate(p); err == nil || !strings.Contains(err.Error(), "recursive rule") {
		t.Fatalf("fresh recursive construction allowed: %v", err)
	}
}

func TestEvaluationUsesLoadedSnapshot(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"cue.mod", "schema"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "cue.mod/module.cue"), []byte("module: \"snapshot.example/test@v0\"\nlanguage: version: \"v0.16.0\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "schema/schema.cue"), []byte("package schema\n#Value: int\nvalue: 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	f, err := parser.Parse(filepath.Join(dir, "main.ewe"), []byte(`use cue "snapshot.example/test/schema" as schema
object data(offset: int) {
    public relation value(v: schema.#Value)
    value(schema.value + offset)
}
ask data(2).value(?v)
`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "schema")); err != nil {
		t.Fatal(err)
	}
	r := evaluate(t, p, 0)
	if len(r.Answers) != 1 {
		t.Fatalf("snapshot did not survive removal of its source: %+v", r)
	}
	if value, err := r.Answers[0].Values["v"].Int64(); err != nil || value != 3 {
		t.Fatalf("runtime reloaded or lost the original schema snapshot: %d, %v", value, err)
	}
}

func traceModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"cue.mod/module.cue": "module: \"trace.example/test@v0\"\nlanguage: version: \"v0.16.0\"\n",
		"trace/trace.cue": `package trace

runs: {
	first: {
		edge: [
			{a: "a", b: "b"},
			{a: "b", b: "c"},
		]
		zero: [{}]
	}
	second: edge: [{a: "x", b: "y"}]
	mistyped: edge: [{a: 1, b: "c"}, {a: "p", b: "q"}]
	misshaped: edge: [{a: "a"}]
}

#Item: {id: string, ok: bool}
raw: [{k: "a", items: a: {id: "a", ok: true}}, {k: "b", items: b: {id: "b", ok: bool}}]
projected: item: [for x in raw {item: x.items[x.k]}]
`,
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func moduleProgram(t *testing.T, dir, source string) *resolve.Program {
	t.Helper()
	f, err := parser.Parse(filepath.Join(dir, "main.ewe"), []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func bindings(r engine.Result) string {
	var out []string
	for _, answer := range r.Answers {
		var names []string
		for name := range answer.Bindings {
			names = append(names, name)
		}
		sort.Strings(names)
		var row []string
		for _, name := range names {
			row = append(row, name+"="+answer.Bindings[name])
		}
		out = append(out, strings.Join(row, " "))
	}
	sort.Strings(out)
	return strings.Join(out, "; ")
}

func TestLoadedFactsMatchLiteralFacts(t *testing.T) {
	dir := traceModule(t)
	p := moduleProgram(t, dir, `use cue "trace.example/test/trace" as trace
protocol Graph { relation edge(a: string, b: string); relation zero() }
object loaded implements Graph { facts trace.runs.first }
object literal implements Graph { edge("a", "b"); edge("b", "c"); zero() }
object both implements Graph { edge("a", "b"); facts trace.runs.first }
object reach(g: Graph) {
    public relation path(a: string, b: string)
    path(?a, ?b) if { g.edge(?a, ?b) }
    path(?a, ?c) if { g.edge(?a, ?b); path(?b, ?c) }
}
ask reach(loaded).path(?a, ?b)
ask reach(literal).path(?a, ?b)
ask loaded.edge(?a, ?b)
ask both.edge(?a, ?b)
ask loaded.zero()
`)
	loaded, literal := evaluate(t, p, 0), evaluate(t, p, 1)
	if got, want := bindings(loaded), bindings(literal); got != want || len(loaded.Answers) != 3 || loaded.Search != "complete" {
		t.Fatalf("loaded facts answered %q, literal facts %q", got, want)
	}
	r := evaluate(t, p, 2)
	var data string
	for _, node := range r.Graph {
		if node.Kind == "fact" {
			data = filepath.Join(dir, "trace/trace.cue")
			if node.Span.Start.Filename != data || node.Span.Start.Line != 6 && node.Span.Start.Line != 7 {
				t.Fatalf("loaded fact proof does not name its data element: %+v", node.Span.Start)
			}
			if strings.Join(node.Inputs, ",") != `"a","b"` && strings.Join(node.Inputs, ",") != `"b","c"` {
				t.Fatalf("loaded fact inputs: %v", node.Inputs)
			}
		}
	}
	if data == "" {
		t.Fatal("no loaded fact proof")
	}
	r = evaluate(t, p, 3)
	if len(r.Answers) != 2 {
		t.Fatalf("literal and loaded copies of a fact were not one answer: %s", bindings(r))
	}
	for _, node := range r.Graph {
		if node.Kind == "answer" && strings.HasPrefix(strings.Join(node.Inputs, ","), `"a","b"`) && len(node.Children) != 2 {
			t.Fatalf("a fact stated twice lost a supporting proof: %+v", node)
		}
	}
	if r := evaluate(t, p, 4); len(r.Answers) != 1 {
		t.Fatalf("zero-arity loaded fact: %+v", r)
	}
}

func TestParameterizedFactSources(t *testing.T) {
	dir := traceModule(t)
	p := moduleProgram(t, dir, `use cue "trace.example/test/trace" as trace
object run(name: string) {
    public relation edge(a: string, b: string)
    relation zero()
    facts trace.runs[name]
}
ask run("first").edge(?a, ?b)
ask run("second").edge(?a, ?b)
ask run("mistyped").edge(?a, ?b)
ask run("misshaped").edge(?a, ?b)
ask run("absent").edge(?a, ?b)
`)
	if got := bindings(evaluate(t, p, 0)); got != `a="a" b="b"; a="b" b="c"` {
		t.Fatalf("first run: %s", got)
	}
	if got := bindings(evaluate(t, p, 1)); got != `a="x" b="y"` {
		t.Fatalf("instances shared data: %s", got)
	}
	r := evaluate(t, p, 2)
	if got := bindings(r); got != `a="p" b="q"` || r.Rejected["constraint_conflict"] == 0 || r.Search != "complete" {
		t.Fatalf("a conflicting loaded fact was not a branch rejection: %s %+v", got, r)
	}
	for _, index := range []int{3, 4} {
		r, err := engine.Evaluate(context.Background(), p, p.Queries[index], engine.QueryOptions(p.Queries[index]))
		var diagnostic *resolve.Error
		if !errors.As(err, &diagnostic) || r.Search != "error" || !strings.Contains(err.Error(), "fact source in run@1") || diagnostic.Span.Start.Line != 5 {
			t.Fatalf("query %d: shape fault was not an anchored evaluator error: %+v, %v", index+1, r, err)
		}
	}
}

func TestBudgetBoundsLoadedFacts(t *testing.T) {
	var data strings.Builder
	data.WriteString("{value: [")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&data, "{v: %d},", i)
	}
	data.WriteString("]}")
	p := program(t, "object data { public relation value(v: int); public relation other(); facts "+data.String()+" }\nask data.value(?v)\nask data.other() with {work_limit: 90}")
	if r := evaluate(t, p, 0); len(r.Answers) != 100 || r.Search != "complete" {
		t.Fatalf("unbounded run: %d %s", len(r.Answers), r.Search)
	}
	for _, limit := range []int64{20, 600} {
		options := engine.QueryOptions(p.Queries[0])
		options.WorkLimit = limit
		r, err := engine.Evaluate(context.Background(), p, p.Queries[0], options)
		if err != nil || r.Search != "incomplete" || r.Reason != "work_limit" || len(r.Answers) >= 100 || r.Work > limit {
			t.Fatalf("limit %d: count=%d search=%s reason=%s work=%d error=%v", limit, len(r.Answers), r.Search, r.Reason, r.Work, err)
		}
		if limit == 600 && len(r.Answers) == 0 {
			t.Fatal("budgeted run discarded loaded answers it had found")
		}
		assertGraph(t, r.Graph)
	}
	if r := evaluate(t, p, 1); r.Search != "incomplete" || r.Reason != "work_limit" {
		t.Fatalf("reading a fact source was not charged to the budget: %+v", r)
	}
}

func TestField(t *testing.T) {
	p := program(t, `object users {
    relation user(u: {id: string, status: string, ...})
    relation path(p: string)
    public relation status(id: string, status: string)
    public relation gone(id: string)
    public relation pick(v: _)
    user(cue {id: "a", status: "ACTIVE"})
    user(cue {id: "b", status: "DEPROVISIONED"})
    user(cue {id: "c", status: "ACTIVE" | "DEPROVISIONED"})
    user(cue {id: "d", status: *"ACTIVE" | "DEPROVISIONED"})
    path(string); path(*"status" | "id"); path("id")
    status(?id, ?s) if { user(?u); field(?u, "id", ?id); field(?u, "status", ?s) }
    gone(?id) if { user(?u); field(?u, "status", "DEPROVISIONED"); field(?u, "id", ?id) }
    pick(?v) if { user(?u); path(?p); field(?u, ?p, ?v) }
}
ask field(cue {a: {b: {c: [1, 2]}}}, "a.b", ?v)
ask field(cue {a: 1, b?: 2, [=~"^p"]: int, ...}, "b", ?v)
ask field(cue {a: 1, b?: 2, [=~"^p"]: int, ...}, "pz", ?v)
ask field(cue {a: 1, ...}, "missing", ?v)
ask users.status("d", ?s)
ask users.gone(?id)
ask users.pick(?v)
ask field(cue {a: 1}, *"a b[" | "a", ?v)
ask field(cue {a: 1}, string, ?v)
ask field(*{s: "a"} | {s: "b"}, "s", ?v)
`)
	r := evaluate(t, p, 0)
	if len(r.Answers) != 1 || r.Answers[0].Values["v"].Unify(p.Context.CompileString(`{c: [1, 2]}`)).Validate() != nil {
		t.Fatalf("nested field not bound: %+v", r.Answers)
	}
	if node := r.Graph[0]; node.Kind != "field" || len(node.Inputs) != 3 || node.Inputs[1] != `"a.b"` {
		t.Fatalf("field proof node: %+v", r.Graph)
	}
	for _, index := range []int{1, 2, 3} {
		if r := evaluate(t, p, index); r.Search != "complete" || len(r.Answers) != 0 || r.Rejected["field_absent"] == 0 {
			t.Fatalf("query %d: an absent field was treated as present: %+v", index+1, r)
		}
	}
	r = evaluate(t, p, 4)
	if len(r.Answers) != 1 || !strings.Contains(r.Answers[0].Display["s"], `*"ACTIVE" | "DEPROVISIONED"`) {
		t.Fatalf("field selected a default: %+v", r.Answers)
	}
	r = evaluate(t, p, 5)
	if got := strings.Join(stringsFor(t, r, "id"), ","); got != "b,c,d" || r.Rejected["constraint_conflict"] == 0 {
		t.Fatalf("field did not filter by unification: %s, %+v", got, r.Rejected)
	}
	r = evaluate(t, p, 6)
	if len(r.Answers) != 4 || r.Rejected["field_path"] == 0 || r.Search != "complete" {
		t.Fatalf("non-concrete paths were not rejected branches: %d answers, %+v", len(r.Answers), r.Rejected)
	}
	for _, index := range []int{7, 8} {
		if r := evaluate(t, p, index); len(r.Answers) != 0 || r.Rejected["field_path"] != 1 {
			t.Fatalf("query %d: a non-concrete literal path was not a rejected branch: %+v", index+1, r)
		}
	}
	if r := evaluate(t, p, 9); len(r.Answers) != 0 || r.Rejected["field_absent"] != 1 {
		t.Fatalf("field selected the default record of a disjunction: %+v", r.Answers)
	}
}

func TestLess(t *testing.T) {
	cases := []struct {
		a, b   string
		reason string // empty when a < b holds
	}{
		{"1", "2", ""},
		{"-3", "-2", ""},
		{"1.5", "2.25", ""},
		{"1", "1.5", ""},
		{"1.5", "2", ""},
		{`"a"`, `"b"`, ""},
		{`'a'`, `'b'`, ""},
		{"2", "1", "not_less"},
		{"3", "3", "not_less"},
		{"2.0", "2", "not_less"},
		{`"b"`, `"a"`, "not_less"},
		{`"a"`, `"a"`, "not_less"},
		{"int", "3", "not_comparable"},
		{"1", ">2", "not_comparable"},
		{"*1 | 2", "3", "not_comparable"},
		{"1", "*2 | 3", "not_comparable"},
		{"1", `"a"`, "not_comparable"},
		{`"a"`, `'b'`, "not_comparable"},
		{"false", "true", "not_comparable"},
		{"null", "null", "not_comparable"},
		{"cue {a: 1}", "cue {a: 2}", "not_comparable"},
	}
	for _, tc := range cases {
		t.Run(tc.a+" < "+tc.b, func(t *testing.T) {
			p := program(t, "ask less("+tc.a+", "+tc.b+")")
			r, err := engine.Evaluate(context.Background(), p, p.Queries[0], engine.QueryOptions(p.Queries[0]))
			if err != nil || r.Search != "complete" {
				t.Fatalf("less faulted: %+v, %v", r, err)
			}
			if tc.reason == "" {
				if len(r.Answers) != 1 || len(r.Graph) != 2 || r.Graph[0].Kind != "less" || len(r.Graph[0].Inputs) != 2 {
					t.Fatalf("less did not hold with a proof: %+v", r)
				}
			} else if len(r.Answers) != 0 || r.Rejected[tc.reason] != 1 || len(r.Rejected) != 1 {
				t.Fatalf("want rejection %s, got %+v", tc.reason, r)
			}
		})
	}
	p := program(t, `object run {
    relation step(n: int, event: string)
    public relation before(first: string, later: string)
    step(1, "list"); step(2, "delete"); step(3, "list"); step(int, "unknown")
    before(?a, ?b) if { step(?i, ?a); step(?j, ?b); less(?i, ?j) }
}
ask run.before("delete", ?later)
`)
	r := evaluate(t, p, 0)
	if got := strings.Join(stringsFor(t, r, "later"), ","); got != "list" || r.Rejected["not_comparable"] == 0 {
		t.Fatalf("less did not order bound steps: %s, %+v", got, r.Rejected)
	}
}

func TestFactsFromComprehensions(t *testing.T) {
	p := moduleProgram(t, traceModule(t), `use cue "trace.example/test/trace" as trace
object projected {
    relation item(item: trace.#Item)
    public relation good(id: string)
    facts trace.projected
    good(?id) if { item(?i); entails(?i, cue {ok: true}); field(?i, "id", ?id) }
}
ask projected.good(?id)
`)
	r, err := engine.Evaluate(context.Background(), p, p.Queries[0], engine.QueryOptions(p.Queries[0]))
	if err != nil || strings.Join(stringsFor(t, r, "id"), ",") != "a" {
		t.Fatalf("facts projected by a comprehension: %+v, %v", r, err)
	}
}
