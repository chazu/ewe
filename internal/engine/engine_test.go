package engine_test

import (
	"context"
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
