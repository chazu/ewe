package parser_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	cueast "cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/token"
	"github.com/chazu/ewe/internal/parser"
	"github.com/chazu/ewe/internal/syntax"
)

func parse(t *testing.T, source string) *syntax.File {
	t.Helper()
	f, err := parser.Parse("example.ewe", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func query(t *testing.T, source string) *syntax.Query {
	t.Helper()
	f := parse(t, source)
	if len(f.Decls) != 1 {
		t.Fatalf("got %d declarations, want one query", len(f.Decls))
	}
	n, ok := f.Decls[0].(*syntax.Query)
	if !ok {
		t.Fatalf("got %T, want query", f.Decls[0])
	}
	return n
}

func TestMilestone(t *testing.T) {
	source, err := os.ReadFile("../../lang-examples/first-milestone.ewe")
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.Parse("first-milestone.ewe", source)
	if err != nil {
		t.Fatal(err)
	}
	if f.Source != string(source) || len(f.Decls) != 10 {
		t.Fatalf("source or declaration count mismatch: %d", len(f.Decls))
	}
	imp := f.Decls[0].(*syntax.Import)
	if imp.Path != "ewe.example/milestone/infra" || imp.Alias != "infra" {
		t.Fatalf("unexpected import: %+v", imp)
	}
	protocol := f.Decls[1].(*syntax.Protocol)
	if protocol.Name != "Inventory" || len(protocol.Relations) != 2 {
		t.Fatalf("unexpected protocol: %+v", protocol)
	}
	constraint := protocol.Relations[0].Parameters[1].Constraint
	selector, ok := constraint.Expr.(*cueast.SelectorExpr)
	if !ok || selector.Sel.(*cueast.Ident).Name != "#Service" {
		t.Fatalf("lost CUE selector: %T", constraint.Expr)
	}
	observed := f.Decls[2].(*syntax.Object)
	if observed.Name != "observed" || len(observed.Members) != 8 || len(observed.Implements) != 1 || observed.Implements[0] != "Inventory" {
		t.Fatalf("unexpected observed object: %+v", observed)
	}
	ledger := observed.Members[1].(*syntax.Clause)
	description := ledger.Head.Args[1].(*syntax.CUEExpr)
	if ledger.Rule || !description.Explicit || !strings.Contains(description.Text, `"dev" | "production"`) {
		t.Fatalf("incomplete fact was not preserved: %+v", ledger)
	}
	if _, ok := description.Expr.(*cueast.StructLit); !ok {
		t.Fatalf("got %T, want CUE struct", description.Expr)
	}
	analysis := f.Decls[3].(*syntax.Object)
	if analysis.Name != "analysis" || len(analysis.Parameters) != 1 || analysis.Parameters[0].Constraint.Text != "Inventory" || len(analysis.Members) != 7 {
		t.Fatalf("unexpected analysis object: %+v", analysis)
	}
	for _, member := range analysis.Members[:3] {
		if !member.(*syntax.Relation).Public {
			t.Fatal("public visibility lost")
		}
	}
	recursive := analysis.Members[4].(*syntax.Clause)
	if !recursive.Rule || len(recursive.Body) != 2 || recursive.Body[0].Receiver.Name != "source" || recursive.Body[1].Receiver != nil {
		t.Fatalf("unexpected recursive rule: %+v", recursive)
	}
	if recursive.Head.Args[0].(*syntax.Variable).Name != "service" || recursive.Body[0].Args[1].(*syntax.Variable).Name != "next" {
		t.Fatal("logical variable identity lost")
	}
	for _, decl := range f.Decls[4:] {
		q := decl.(*syntax.Query)
		if q.Goal.Receiver.Name != "analysis" || !q.Goal.Receiver.Instantiated || len(q.Goal.Receiver.Args) != 1 || q.Goal.Receiver.Args[0].(*syntax.CUEExpr).Text != "observed" {
			t.Fatalf("unexpected query receiver: %+v", q.Goal.Receiver)
		}
	}
	limited := f.Decls[9].(*syntax.Query)
	if limited.Options == nil || !strings.Contains(limited.Options.Text, "work_limit: 1") {
		t.Fatal("query options lost")
	}
	// CUE fragments remain intact slices of the original Ewe source.
	for _, expr := range []*syntax.CUEExpr{constraint, description, limited.Options} {
		span := expr.Range()
		if string(source[span.Start.Offset:span.End.Offset]) != expr.Text || span.Start.Filename != "first-milestone.ewe" {
			t.Fatalf("bad fragment span: %+v", span)
		}
	}
}

func TestCUEExpressionBoundaries(t *testing.T) {
	cases := []struct {
		name, expression string
	}{
		{"scalar", `42`},
		{"constraint", `int & >=2 & <=10`},
		{"default", `*"production" | "dev"`},
		{"reference", `infra.#Production`},
		{"call", `strings.Join(["a", "b"], ",")`},
		{"nested", `cue {records: [{name: "a, ) }", values: [1, 2]}, {name: "b"}]}`},
		{"comprehension", `cue {values: [for x in [1, 2] {x * 2}]}`},
		{"optional", `cue {name?: string, [string]: int}`},
		{"interpolation", `"name: \(strings.Join(["a", "b"], ",")), ) }"`},
		{"successive interpolation", `"\(1), \(2)"`},
		{"nested interpolation", `"outer \("inner \(1)") } ,"`},
		{"raw interpolation", `#"value \#(strings.Join(["x", "y"], ",")) } )"#`},
		{"raw literal", `##"braces { }, commas, quotes " and \(noInterpolation)"##`},
		{"multiline", "cue {text: \"\"\"\n    braces }, comma, and \\(1 + 2)\n    \"\"\"\n}"},
		{"bytes", `'a, ) }'`},
		{"attributes", `cue {value: string @tag(example)}`},
		{"comments", "cue {\n// }, ) and commas, are trivia\nvalue: int & >=1\n}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := query(t, "ask inspect("+tc.expression+", ?answer)")
			if len(q.Goal.Args) != 2 || q.Goal.Args[1].(*syntax.Variable).Name != "answer" {
				t.Fatalf("CUE expression swallowed a logical argument: %+v", q.Goal.Args)
			}
			expr := q.Goal.Args[0].(*syntax.CUEExpr)
			want := strings.TrimPrefix(tc.expression, "cue ")
			if expr.Text != want || expr.Expr == nil {
				t.Fatalf("got CUE fragment %q, want %q", expr.Text, want)
			}
		})
	}
}

func TestCUEOwnsExpressionSemantics(t *testing.T) {
	q := query(t, `ask sum(1 + 2 * 3, ?result)`)
	expr := q.Goal.Args[0].(*syntax.CUEExpr)
	binary, ok := expr.Expr.(*cueast.BinaryExpr)
	if !ok || binary.Op != token.ADD || binary.Y.(*cueast.BinaryExpr).Op != token.MUL {
		t.Fatalf("CUE precedence lost: %T", expr.Expr)
	}
	// Evaluation is explicitly a separate step performed by this test.
	v := cuecontext.New().BuildExpr(expr.Expr)
	got, err := v.Int64()
	if err != nil || got != 7 {
		t.Fatalf("delegated expression evaluates to %d, %v", got, err)
	}
}

func TestParserDoesNotLoadOrResolve(t *testing.T) {
	f := parse(t, `use cue "nonexistent.example/schema" as missing
object unresolved(source: UnknownProtocol) {
    relation accepts(value: missing.#Unknown)
    accepts(cue {value: another.unresolvedReference})
}
ask unresolved(notYetDefined).accepts(?answer)
`)
	if len(f.Decls) != 3 {
		t.Fatal("syntax-only parsing unexpectedly rejected unresolved references")
	}
}

func TestEmptyListsAndSeparators(t *testing.T) {
	f := parse(t, `protocol Empty {}
object empty() implements Empty, Other {
    relation fact()
    fact(); fact() if {}
}
ask empty().fact(); ask fact()
`)
	if len(f.Decls) != 4 {
		t.Fatalf("got %d declarations", len(f.Decls))
	}
	object := f.Decls[1].(*syntax.Object)
	if len(object.Implements) != 2 || object.Members[1].(*syntax.Clause).Rule || !object.Members[2].(*syntax.Clause).Rule {
		t.Fatal("empty facts/rules or protocol list lost")
	}
	q := f.Decls[2].(*syntax.Query)
	if !q.Goal.Receiver.Instantiated || len(q.Goal.Receiver.Args) != 0 {
		t.Fatal("empty object instantiation lost")
	}
	parse(t, "// only trivia\n")
	parse(t, "")
}

func TestFactSources(t *testing.T) {
	source := `object run(name: string) {
    relation next(step: int, following: int)
    facts trace.runs[name]
    facts {next: [{step: 1, following: 2}]}; facts(1)
    next(?a, ?b) if { facts(?a, ?b) }
}
`
	members := parse(t, source).Decls[0].(*syntax.Object).Members
	if len(members) != 5 {
		t.Fatalf("got %d members", len(members))
	}
	for i, want := range []string{"facts trace.runs[name]", "facts {next: [{step: 1, following: 2}]}"} {
		n, ok := members[i+1].(*syntax.FactSource)
		if !ok {
			t.Fatalf("member %d is %T, want a fact source", i+1, members[i+1])
		}
		span := n.Range()
		if got := source[span.Start.Offset:span.End.Offset]; got != want || n.Expr.Text != strings.TrimPrefix(want, "facts ") || n.Expr.Explicit {
			t.Fatalf("fact source span %q, expression %q", got, n.Expr.Text)
		}
		if span.Start.Line != i+3 || span.Start.Column != 5 {
			t.Fatalf("fact source position %+v", span.Start)
		}
	}
	if _, ok := members[1].(*syntax.FactSource).Expr.Expr.(*cueast.IndexExpr); !ok {
		t.Fatal("fact source expression was not delegated to CUE")
	}
	if head, ok := members[3].(*syntax.Clause); !ok || head.Head.Relation != "facts" || len(head.Head.Args) != 1 {
		t.Fatalf("facts( did not parse as a goal for resolution to reject: %T", members[3])
	}
	if goal := members[4].(*syntax.Clause).Body[0]; goal.Relation != "facts" {
		t.Fatal("facts( in a body did not parse as a goal")
	}
	if _, err := parser.Parse("broken.ewe", []byte("object o {\n    facts\n}")); err == nil || !strings.Contains(err.Error(), "broken.ewe:2:10: expected CUE expression") {
		t.Fatalf("empty fact source: %v", err)
	}
}

func TestMultilineParametersAndArguments(t *testing.T) {
	f := parse(t, `object example(
    source: Inventory,
    limit: int &
        >=1,
) {
    relation result(
        value: {items: [...string]},
    )
    result(
        cue {
            items: ["one", "two"]
        },
    )
}
ask example(observed, 2).result(
    ?value,
)
`)
	object := f.Decls[0].(*syntax.Object)
	if len(object.Parameters) != 2 || len(object.Members) != 2 || len(f.Decls[1].(*syntax.Query).Goal.Args) != 1 {
		t.Fatal("multiline argument boundaries lost")
	}
}

func TestDiagnostics(t *testing.T) {
	cases := []struct {
		name, source, marker, message string
		cueCause                      bool
	}{
		{"declaration", "\n// comment\nunknown", "unknown", "expected use", false},
		{"missing alias", `use cue "infra" nope`, "nope", "expected as", false},
		{"missing parameter colon", `protocol P { relation r(value int) }`, "int", "expected :", false},
		{"variable name", `ask r(?, 1)`, ",", "expected IDENT", false},
		{"variable inside CUE", `ask r(cue {value: ?x})`, "?x", "CUE expression", true},
		{"mismatched delimiter", `ask r([1, 2})`, "}", "mismatched delimiter", false},
		{"explicit cue", `ask r(cue 1)`, "1", "expected CUE struct", false},
		{"query options", `ask r() with 1`, "1", "expected CUE struct", false},
		{"trailing input", `ask r() garbage`, "garbage", "statement separator", false},
		{"invalid CUE", "\nobject o {\n    r(cue {value: >= })\n}", "}", "CUE expression", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.Parse("broken.ewe", []byte(tc.source))
			if f != nil || err == nil {
				t.Fatalf("expected diagnostic, got %v, %v", f, err)
			}
			var diagnostic *parser.Error
			if !errors.As(err, &diagnostic) || !strings.Contains(diagnostic.Message, tc.message) {
				t.Fatalf("unexpected diagnostic: %v", err)
			}
			wantOffset := strings.Index(tc.source, tc.marker)
			position := diagnostic.Span.Start
			prefix := tc.source[:wantOffset]
			wantLine := strings.Count(prefix, "\n") + 1
			wantColumn := wantOffset - strings.LastIndex(prefix, "\n")
			if position.Filename != "broken.ewe" || position.Offset != wantOffset || position.Line != wantLine || position.Column != wantColumn {
				t.Fatalf("got position %+v, want offset %d line %d column %d", position, wantOffset, wantLine, wantColumn)
			}
			if tc.cueCause && errors.Unwrap(err) == nil {
				t.Fatal("underlying CUE diagnostic lost")
			}
		})
	}
}

func TestUnterminatedSource(t *testing.T) {
	for _, source := range []string{
		`object o {`,
		`protocol P {`,
		`object o { r(?x) if {`,
		`ask r(cue { value: [1, 2]`,
		`ask r("unterminated`,
		`ask r("\(missing`,
		`ask r("\("nested \(missing`,
		`ask r("\(1) unterminated`,
	} {
		t.Run(source, func(t *testing.T) {
			if _, err := parser.Parse("broken.ewe", []byte(source)); err == nil {
				t.Fatal("expected diagnostic for unterminated source")
			}
		})
	}
}

func TestCRLFAndByteColumns(t *testing.T) {
	source := "// π\r\nobject o {\r\n    r(cue {label: \"λ\", value: >= })\r\n}"
	_, err := parser.Parse("unicode.ewe", []byte(source))
	var diagnostic *parser.Error
	if !errors.As(err, &diagnostic) {
		t.Fatalf("expected diagnostic, got %v", err)
	}
	offset := strings.Index(source, "}")
	column := offset - strings.LastIndex(source[:offset], "\n")
	if got := diagnostic.Span.Start; got.Offset != offset || got.Line != 3 || got.Column != column {
		t.Fatalf("unexpected mapped position: %+v", got)
	}
}

func TestCUECommentsAndOriginalSpans(t *testing.T) {
	source := "ask source.read(cue {\n// preserve this comment\nvalue: int\n}, ?x)\n"
	q := query(t, source)
	expr := q.Goal.Args[0].(*syntax.CUEExpr)
	structure := expr.Expr.(*cueast.StructLit)
	field := structure.Elts[0].(*cueast.Field)
	if len(field.Comments()) == 0 {
		t.Fatal("delegated CUE comments were discarded")
	}
	if got := expr.Span.Start.Offset + field.Pos().Offset(); source[got:got+5] != "value" {
		t.Fatal("CUE AST positions cannot be mapped back into Ewe source")
	}
	span := q.Goal.Receiver.Range()
	if source[span.Start.Offset:span.End.Offset] != "source" {
		t.Fatal("bad receiver span")
	}
}

func FuzzParse(f *testing.F) {
	for _, source := range []string{"", `ask r(?x, cue {value: int & >=1})`, `ask r("\("nested \(1)")")`, `object o { r(?x) if { source.r(?x) } }`} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		_, _ = parser.Parse("fuzz.ewe", []byte(source))
	})
}
