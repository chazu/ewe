package resolve_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/load"
	"github.com/chazu/ewe/internal/parser"
	"github.com/chazu/ewe/internal/resolve"
	"github.com/chazu/ewe/internal/syntax"
)

func parsed(t *testing.T, filename, source string) *syntax.File {
	t.Helper()
	f, err := parser.Parse(filename, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func resolved(t *testing.T, source string) *resolve.Program {
	t.Helper()
	p, err := resolve.Resolve(parsed(t, "example.ewe", source), &load.Config{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	filename := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "cue.mod/module.cue", "module: \"fixture.example/test@v0\"\nlanguage: version: \"v0.16.0\"\n")
	write(t, dir, "common/common.cue", "package common\n#Name: string & =~\"^[a-z]+$\"\n")
	write(t, dir, "schema/types.cue", `package schema
import "fixture.example/test/common"
#Record: {name: common.#Name, count: int & >=1}
#Production: #Record & {count: >=2}
`)
	write(t, dir, "schema/data.cue", "package schema\nlabel: \"loaded\"\n")
	return dir
}

func TestMilestoneResolution(t *testing.T) {
	filename, err := filepath.Abs("../../lang-examples/first-milestone.ewe")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	f := parsed(t, filename, string(source))
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Imports) != 1 || len(p.Protocols) != 1 || len(p.Objects) != 2 || len(p.Queries) != 6 {
		t.Fatalf("unexpected program counts: imports=%d protocols=%d objects=%d queries=%d", len(p.Imports), len(p.Protocols), len(p.Objects), len(p.Queries))
	}
	observed := p.Objects["observed"]
	if !observed.Relations["service"].Public || len(observed.Clauses) != 8 {
		t.Fatal("protocol did not supply the observed public interface")
	}
	ledger := observed.Clauses[1].Head.Args[1].Value
	if _, err := ledger.LookupPath(cue.ParsePath("environment")).String(); err == nil {
		t.Fatal("resolution invented ledger's environment")
	}
	if _, err := ledger.LookupPath(cue.ParsePath("replicas")).Int64(); err == nil {
		t.Fatal("resolution invented ledger's replica count")
	}
	if err := ledger.Validate(); err != nil {
		t.Fatalf("partial CUE description is invalid: %v", err)
	}
	analysis := p.Objects["analysis"]
	if analysis.Parameters[0].Protocol != p.Protocols["Inventory"] {
		t.Fatal("protocol-valued object parameter unresolved")
	}
	recursive := analysis.Clauses[1]
	if recursive.Head.Args[1].Variable != recursive.Body[1].Args[1].Variable || recursive.Body[0].Args[1].Variable != recursive.Body[1].Args[0].Variable {
		t.Fatal("variables do not share identity within the recursive clause")
	}
	if recursive.Body[0].Receiver.Parameter != analysis.Parameters[0] || recursive.Body[1].Relation != analysis.Relations["reachable"] {
		t.Fatal("recursive goal targets unresolved")
	}
	if analysis.Clauses[2].Body[1].Builtin != "entails" || analysis.Clauses[3].Body[1].Builtin != "refine" {
		t.Fatal("constraint builtin targets unresolved")
	}
	production := analysis.Clauses[2].Body[1].Args[1].Value
	if value, err := production.LookupPath(cue.ParsePath("environment")).String(); err != nil || value != "production" {
		t.Fatalf("imported CUE definition unresolved: %q, %v", value, err)
	}
	for _, query := range p.Queries {
		if query.Goal.Receiver.Object != analysis || query.Goal.Receiver.Args[0].Object.Object != observed {
			t.Fatal("object construction did not bind the observed inventory")
		}
	}
	if p.Queries[1].Variables["id"] == p.Queries[3].Variables["id"] {
		t.Fatal("variable identity leaked between queries")
	}
	if limit, err := p.Queries[5].Options.LookupPath(cue.ParsePath("work_limit")).Int64(); err != nil || limit != 1 {
		t.Fatalf("query options unresolved: %d, %v", limit, err)
	}
}

func TestImportsSchemasAndBuiltins(t *testing.T) {
	dir := module(t)
	source := `use cue "fixture.example/test/schema" as schema
use cue "strings" as strings
protocol Data { relation record(value: schema.#Record) }
object data implements Data {
    record(cue {name: "billing", count: int & >=1})
}
object labels {
    public relation label(value: string)
    label(strings.ToUpper(schema.label))
}
ask data.record(?record)
ask labels.label(?label)
`
	f := parsed(t, filepath.Join(dir, "main.ewe"), source)
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	value, err := p.Objects["labels"].Clauses[0].Head.Args[0].Value.String()
	if err != nil || value != "LOADED" {
		t.Fatalf("imported package data or builtin failed: %q, %v", value, err)
	}
	constraint := p.Protocols["Data"].Relations["record"].Constraints[0]
	if err := constraint.Unify(p.Context.CompileString(`{name: "INVALID", count: 1}`)).Validate(); err == nil {
		t.Fatal("transitive imported schema constraints were lost")
	}
	// Wrapping a value in a definition would accidentally close this struct.
	open := p.Objects["data"].Clauses[0].Head.Args[0].Value
	if err := open.Unify(p.Context.CompileString(`{extra: true}`)).Validate(); err != nil {
		t.Fatalf("CUE expression's open struct was closed by the adapter: %v", err)
	}
	if err := constraint.Unify(p.Context.CompileString(`{extra: true}`)).Validate(); err == nil {
		t.Fatal("imported definition's closedness was lost")
	}
}

func TestAliasShadowingAndSelectorLabels(t *testing.T) {
	dir := module(t)
	f := parsed(t, filepath.Join(dir, "main.ewe"), `use cue "fixture.example/test/schema" as schema
object values {
    public relation value(v: _)
    value(cue {schema: "local", selected: schema})
    value(cue {nested: {schema: 42}, selected: nested.schema})
    value(cue {let schema = "local", selected: schema})
    value(cue {selected: [for schema in [1, 2] {schema}]})
}

ask values.value(?v)
`)
	p, err := resolve.Resolve(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	value := p.Objects["values"].Clauses[0].Head.Args[0].Value
	if selected, err := value.LookupPath(cue.ParsePath("selected")).String(); err != nil || selected != "local" {
		t.Fatalf("local CUE binding was shadowed by an import: %q, %v", selected, err)
	}
}

func TestImportAliasCannotCollideWithBridgeFields(t *testing.T) {
	dir := module(t)
	f := parsed(t, filepath.Join(dir, "main.ewe"), `use cue "fixture.example/test/schema" as eweImport0
object data { public relation label(v: string); label(eweImport0.label) }
ask data.label(?v)
`)
	if _, err := resolve.Resolve(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestHiddenAndDefinitionParameterNames(t *testing.T) {
	p := resolved(t, `object values(_limit: int & >=1, #Name: string) {
    public relation pair(limit: int, name: string)
    pair(_limit, #Name)
}
ask values(3, "example").pair(?limit, ?name)
`)
	args := p.Queries[0].Goal.Receiver.Args
	if limit, err := args[0].Value.Int64(); err != nil || limit != 3 {
		t.Fatalf("hidden parameter not bound: %d, %v", limit, err)
	}
	if name, err := args[1].Value.String(); err != nil || name != "example" {
		t.Fatalf("definition parameter not bound: %q, %v", name, err)
	}
}

func TestProtocolConformanceAndForwardReferences(t *testing.T) {
	p := resolved(t, `ask policy(inventory).value(?x)
object policy(source: Data) {
    public relation value(v: int & >=1)
    value(?x) if { source.value(?x) }
}
object inventory implements Data {
    relation value(v: >=1 & int)
    value(2)
}
protocol Data { relation value(v: int & >=1) }
`)
	if !p.Objects["inventory"].Relations["value"].Public {
		t.Fatal("restating a protocol signature hid its public relation")
	}
	if p.Queries[0].Goal.Receiver.Args[0].Object.Object != p.Objects["inventory"] {
		t.Fatal("forward object reference was not resolved")
	}
	// Structural conformance also allows an object without implements when it
	// explicitly declares the matching public interface.
	resolved(t, `protocol P { relation value(v: string) }
object data { public relation value(v: string); value("ok") }
object policy(source: P) { public relation value(v: string); value(?x) if { source.value(?x) } }
ask policy(data).value(?x)
`)
}

func TestObjectParametersAndNestedConstruction(t *testing.T) {
	p := resolved(t, `protocol P { relation value(v: int) }
object data(limit: int & >=1) implements P { value(limit) }
object forward(source: P) implements P { value(?x) if { source.value(?x) } }
ask forward(forward(data(3))).value(?x)
`)
	outer := p.Queries[0].Goal.Receiver
	inner := outer.Args[0].Object.Args[0].Object
	if inner.Object != p.Objects["data"] {
		t.Fatal("nested object constructor target unresolved")
	}
	if value, err := inner.Args[0].Value.Int64(); err != nil || value != 3 {
		t.Fatalf("nested CUE constructor argument unresolved: %d, %v", value, err)
	}
	// Object body descriptions remain parameterized templates until evaluation.
	if _, err := p.Objects["data"].Clauses[0].Head.Args[0].Value.Int64(); err == nil {
		t.Fatal("constructor value leaked into the reusable object's template")
	}
	resolved(t, `object interval(lower: int, upper: int & >lower) {
    public relation range(lo: int, hi: int)
    range(lower, upper)
}
ask interval(1, 2).range(?lo, ?hi)
`)
}

func TestDependencyForwarding(t *testing.T) {
	p := resolved(t, `protocol P { relation value(v: string) }
object data implements P { value("ok") }
object forward(source: P) implements P { value(?x) if { source.value(?x) } }
object wrapper(source: P) implements P { value(?x) if { forward(source).value(?x) } }
ask wrapper(data).value(?x)
`)
	goal := p.Objects["wrapper"].Clauses[0].Body[0]
	if goal.Receiver.Args[0].Object.Parameter != p.Objects["wrapper"].Parameters[0] {
		t.Fatal("forwarded protocol dependency did not retain its parameter identity")
	}
}

func TestResolutionDiagnostics(t *testing.T) {
	cases := []struct{ name, source, message string }{
		{"duplicate global", `object x {}; protocol x {}`, "duplicate global"},
		{"duplicate protocol relation", `protocol P { relation r(); relation r() }`, "duplicate relation"},
		{"duplicate local relation", `object x { relation r(); relation r() }`, "duplicate relation"},
		{"duplicate relation parameter", `object x { relation r(v: int, v: int) }`, "duplicate parameter"},
		{"duplicate object parameter", `object x(v: int, v: int) {}`, "duplicate or import-shadowing"},
		{"unknown protocol", `object x implements Missing {}`, "unknown protocol"},
		{"duplicate implements", `protocol P {}; object x implements P, P {}`, "duplicate implemented protocol"},
		{"conflicting protocols", `protocol P { relation r(v: int) }; protocol Q { relation r(v: string) }; object x implements P, Q {}`, "conflicting protocol relation"},
		{"restated protocol mismatch", `protocol P { relation r(v: int) }; object x implements P { relation r(v: string) }`, "does not match its protocol"},
		{"unknown clause head", `object x { missing(1) }`, "unknown relation"},
		{"unknown body relation", `object x { relation r(); r() if { missing() } }`, "unknown relation"},
		{"unknown object", `ask missing.r()`, "unknown object"},
		{"unknown receiver parameter", `object x { relation r(); r() if { source.r() } }`, "unknown object"},
		{"unknown query relation", `object x {}; ask x.missing()`, "unknown relation"},
		{"arity", `object x { public relation r(v: int) }; ask x.r()`, "expects 1 arguments"},
		{"builtin arity", `ask entails(1)`, "expects 2 arguments"},
		{"builtin declaration", `object x { relation refine() }`, "is reserved"},
		{"builtin head", `object x { entails(1, int) }`, "clause head must"},
		{"field arity", `ask field(cue {a: 1}, "a")`, "expects 3 arguments"},
		{"field declaration", `object x { relation field(v: _) }`, "is reserved"},
		{"field path kind", `ask field(cue {a: 1}, 1, ?v)`, "field path must be a CUE string"},
		{"less arity", `ask less(1)`, "expects 2 arguments"},
		{"less declaration", `object x { relation less(a: int, b: int) }`, "is reserved"},
		{"field path type", `ask field(cue {a: 1}, int, ?v)`, "field path must be a CUE string"},
		{"field path syntax", `ask field(cue {a: 1}, "a b[", ?v)`, "invalid field path"},
		{"directed head", `object x { public relation r(); x.r() }`, "clause head must"},
		{"private query", `object x { relation r() }; ask x.r()`, "is private"},
		{"private body", `object x { relation r() }; object y { relation r(); r() if { x.r() } }`, "is private"},
		{"object constructor arity", `object x(v: int) { public relation r() }; ask x.r()`, "object x expects 1 arguments"},
		{"immutable logical argument", `object x(v: int) { public relation r() }; ask x(?v).r()`, "cannot be logical variables"},
		{"CUE parameter as object", `object x(v: int) { relation r(); r() if { v.r() } }`, "cannot receive goals"},
		{"dependency instantiation", `protocol P { relation r() }; object x(v: P) { relation r(); r() if { v().r() } }`, "cannot be instantiated"},
		{"missing public interface", `protocol P { relation r() }; object data { relation r() }; object x(v: P) { public relation r() }; ask x(data).r()`, "missing public relation"},
		{"argument protocol mismatch", `protocol P { relation r(v: int) }; object data { public relation r(v: string) }; object x(v: P) { public relation r() }; ask x(data).r()`, "different argument constraints"},
		{"object dependency value", `protocol P {}; object x(v: P) { public relation r() }; ask x(42).r()`, "expected an object name"},
		{"object argument type", `object x(v: int) { public relation r() }; ask x("bad").r()`, "object arguments conflict"},
		{"cross parameter conflict", `object x(lo: int, hi: int & >lo) { public relation r() }; ask x(2, 1).r()`, "object arguments conflict"},
		{"fact type", `object x { relation r(v: string); r(42) }`, "fact argument 1 conflicts"},
		{"undefined CUE reference", `object x { relation r(v: _); r(cue {value: missing}) }`, "reference \"missing\" not found"},
		{"invalid options", `object x { public relation r() }; ask x.r() with {work_limit: -1}`, "invalid query options"},
		{"unknown options", `object x { public relation r() }; ask x.r() with {surprise: true}`, "invalid query options"},
		{"incomplete options", `object x { public relation r() }; ask x.r() with {work_limit: int}`, "invalid query options"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := resolve.Resolve(parsed(t, "broken.ewe", tc.source), &load.Config{Dir: t.TempDir()})
			var diagnostic *resolve.Error
			if p != nil || !errors.As(err, &diagnostic) || !strings.Contains(diagnostic.Message, tc.message) {
				t.Fatalf("expected %q, got program=%v error=%v", tc.message, p, err)
			}
			if diagnostic.Span.Start.Filename != "broken.ewe" || diagnostic.Span.Start.Line < 1 {
				t.Fatalf("lost original source location: %+v", diagnostic.Span)
			}
		})
	}
}

func TestDefaultsParticipateInProtocolConformance(t *testing.T) {
	f := parsed(t, "defaults.ewe", `protocol P { relation r(v: *1 | 2) }
object x implements P { relation r(v: 1 | *2) }
`)
	if _, err := resolve.Resolve(f, &load.Config{Dir: t.TempDir()}); err == nil {
		t.Fatal("different defaults were treated as equivalent protocol constraints")
	}
}

func TestCUEDiagnosticSourceMapping(t *testing.T) {
	dir := module(t)
	source := "use cue \"fixture.example/test/schema\" as schema\nobject x {\n    relation r(v: _)\n    r(cue {valid: schema.label, bad: missing})\n}"
	f := parsed(t, "broken.ewe", source)
	_, err := resolve.Resolve(f, &load.Config{Dir: dir})
	var diagnostic *resolve.Error
	if !errors.As(err, &diagnostic) {
		t.Fatalf("expected resolution diagnostic, got %v", err)
	}
	position := diagnostic.Span.Start
	offset := strings.Index(source, "missing")
	column := offset - strings.LastIndex(source[:offset], "\n")
	if position.Offset != offset || position.Line != 4 || position.Column != column || position.Filename != "broken.ewe" || errors.Unwrap(err) == nil {
		t.Fatalf("CUE error did not map through generated imports: %+v, %v", position, err)
	}
}

func TestMissingAndInvalidImports(t *testing.T) {
	dir := module(t)
	for _, path := range []string{"fixture.example/test/missing", ""} {
		source := "use cue \"" + path + "\" as missing\nobject empty {}"
		_, err := resolve.Resolve(parsed(t, "imports.ewe", source), &load.Config{Dir: dir})
		var diagnostic *resolve.Error
		if !errors.As(err, &diagnostic) || diagnostic.Span.Start.Filename != "imports.ewe" || !strings.Contains(diagnostic.Message, "CUE import") {
			t.Fatalf("missing import did not fail explicitly: %v", err)
		}
	}
	write(t, dir, "schema/broken.cue", "package schema\nbroken: 1 & 2\n")
	_, err := resolve.Resolve(parsed(t, "imports.ewe", `use cue "fixture.example/test/schema" as unused`), &load.Config{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "conflicting values") {
		t.Fatalf("unused invalid import was not validated: %v", err)
	}
}

func TestSyntaxAndConfigurationRemainUnchanged(t *testing.T) {
	dir := module(t)
	f := parsed(t, "source.ewe", `use cue "fixture.example/test/schema" as schema
object data { public relation label(v: string); label(schema.label) }
ask data.label(?v)
`)
	expr := f.Decls[1].(*syntax.Object).Members[1].(*syntax.Clause).Head.Args[0].(*syntax.CUEExpr)
	identifier := expr.Expr.(*ast.SelectorExpr).X.(*ast.Ident)
	if identifier.Node != nil {
		t.Fatal("expected unresolved imported identifier before resolution")
	}
	config := &load.Config{Dir: dir, Overlay: map[string]load.Source{filepath.Join(dir, "unrelated.cue"): load.FromString("unrelated: true")}}
	for i := 0; i < 2; i++ {
		if _, err := resolve.Resolve(f, config); err != nil {
			t.Fatal(err)
		}
	}
	if identifier.Node != nil || len(config.Overlay) != 1 || config.Context != nil || config.Dir != dir {
		t.Fatal("resolution mutated its input syntax or loader configuration")
	}
	if _, err := os.Stat(filepath.Join(dir, "ewe__imports__.cue")); !os.IsNotExist(err) {
		t.Fatal("virtual CUE bridge was written to disk")
	}
	var workers sync.WaitGroup
	for i := 0; i < 3; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if _, err := resolve.Resolve(f, config); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
}

func TestRepeatedResolutionRefreshesImports(t *testing.T) {
	dir := module(t)
	f := parsed(t, "source.ewe", `use cue "fixture.example/test/schema" as schema
object data { public relation label(v: string); label(schema.label) }
ask data.label(?v)
`)
	for _, label := range []string{"first", "second"} {
		write(t, dir, "schema/data.cue", "package schema\nlabel: \""+label+"\"\n")
		p, err := resolve.Resolve(f, &load.Config{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		value, err := p.Objects["data"].Clauses[0].Head.Args[0].Value.String()
		if err != nil || value != label {
			t.Fatalf("stale CUE import snapshot: %q, %v", value, err)
		}
	}
}

func TestFactSourceDiagnostics(t *testing.T) {
	cases := []struct{ name, facts, message string }{
		{"unknown relation", `{edge: [{a: 1, b: 2}], missing: []}`, "field missing names no relation"},
		{"not a struct", `[{a: 1, b: 2}]`, "want a struct of relation fields"},
		{"not a list", `{edge: {a: 1, b: 2}}`, "edge: want a list of facts"},
		{"default list", `{edge: *[] | [{a: 1, b: 2}]}`, "not a disjunction with a default"},
		{"not a struct element", `{edge: [{a: 1, b: 2}, 3]}`, "edge fact 2: want a struct"},
		{"missing field", `{edge: [{a: 1}]}`, "edge fact 1: missing field b"},
		{"optional field is missing", `{edge: [{a: 1, b?: 2}]}`, "edge fact 1: missing field b"},
		{"extra field", `{edge: [{a: 1, b: 2, c: 3}]}`, "edge fact 1: unexpected field c"},
		{"incompatible value", `{edge: [{a: 1, b: 2}, {a: 1, b: "two"}]}`, "edge fact 2 field b conflicts with relation edge"},
		{"unparameterized incomplete source", `{edge: [{a: 1, b: 2}]}.absent`, "fact source: "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := "object x {\n    relation edge(a: int, b: int)\n    facts " + tc.facts + "\n}\n"
			p, err := resolve.Resolve(parsed(t, "broken.ewe", source), &load.Config{Dir: t.TempDir()})
			var diagnostic *resolve.Error
			if p != nil || !errors.As(err, &diagnostic) || !strings.Contains(diagnostic.Message, tc.message) {
				t.Fatalf("expected %q, got program=%v error=%v", tc.message, p, err)
			}
			if start := diagnostic.Span.Start; start.Filename != "broken.ewe" || start.Offset != strings.Index(source, "facts") || start.Line != 3 {
				t.Fatalf("diagnostic not anchored at the facts member: %+v", diagnostic.Span)
			}
		})
	}
	for _, source := range []string{`object x { facts(1) }`, `object x { relation facts() }`, `object x { relation r(); r() if { facts() } }`} {
		if _, err := resolve.Resolve(parsed(t, "broken.ewe", source), &load.Config{Dir: t.TempDir()}); err == nil {
			t.Fatalf("facts used as a relation: %s", source)
		}
	}
}

func TestFactSources(t *testing.T) {
	p := resolved(t, `protocol Trace { relation step(n: int, label: string) }
object recorded implements Trace {
    relation edge(a: int, b: int)
    facts {step: [{n: 1, label: "a"}, {label: "b", n: 2}], edge: [{a: 1, b: 2}]}
    facts {edge: []}
}
object run(name: string) implements Trace {
    facts {clean: {step: [{n: 1, label: "a"}]}, other: {step: "not a list"}}[name]
}
`)
	recorded := p.Objects["recorded"]
	if len(recorded.FactSources) != 2 {
		t.Fatalf("got %d fact sources", len(recorded.FactSources))
	}
	facts, err := p.Facts(recorded, recorded.FactSources[0], recorded.FactSources[0].Value, func() bool { return true })
	if err != nil || len(facts) != 3 {
		t.Fatalf("facts: %d, %v", len(facts), err)
	}
	if facts[1].Relation != recorded.Relations["step"] || facts[2].Relation != recorded.Relations["edge"] {
		t.Fatal("facts lost their relations")
	}
	if label, err := facts[1].Values[1].String(); err != nil || label != "b" {
		t.Fatalf("fields were not read by parameter name: %q, %v", label, err)
	}
	if facts[0].Span != recorded.FactSources[0].Syntax.Span {
		t.Fatalf("inline fact did not fall back to the member span: %+v", facts[0].Span)
	}
	read := 0
	facts, err = p.Facts(recorded, recorded.FactSources[0], recorded.FactSources[0].Value, func() bool { read++; return read < 4 })
	if err != nil || len(facts) != 1 {
		t.Fatalf("refused charge did not stop reading: %d, %v", len(facts), err)
	}
	if run := p.Objects["run"]; len(run.FactSources) != 1 {
		t.Fatal("parameter-dependent fact source was not deferred to evaluation")
	}
}
