package cuefunc

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/token"
)

func TestGoToCUEExpr(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		expr, err := goToCUEExpr(nil)
		if err != nil {
			t.Fatal(err)
		}
		ident, ok := expr.(*ast.Ident)
		if !ok {
			t.Fatalf("expected *ast.Ident, got %T", expr)
		}
		if ident.Name != "null" {
			t.Fatalf("expected null, got %s", ident.Name)
		}
	})

	t.Run("string", func(t *testing.T) {
		expr, err := goToCUEExpr("hello")
		if err != nil {
			t.Fatal(err)
		}
		lit, ok := expr.(*ast.BasicLit)
		if !ok {
			t.Fatalf("expected *ast.BasicLit, got %T", expr)
		}
		if lit.Kind != token.STRING {
			t.Fatalf("expected STRING token, got %v", lit.Kind)
		}
		if lit.Value != `"hello"` {
			t.Fatalf("expected %q, got %q", `"hello"`, lit.Value)
		}
	})

	t.Run("bool_true", func(t *testing.T) {
		expr, err := goToCUEExpr(true)
		if err != nil {
			t.Fatal(err)
		}
		ident, ok := expr.(*ast.Ident)
		if !ok {
			t.Fatalf("expected *ast.Ident, got %T", expr)
		}
		if ident.Name != "true" {
			t.Fatalf("expected true, got %s", ident.Name)
		}
	})

	t.Run("bool_false", func(t *testing.T) {
		expr, err := goToCUEExpr(false)
		if err != nil {
			t.Fatal(err)
		}
		ident := expr.(*ast.Ident)
		if ident.Name != "false" {
			t.Fatalf("expected false, got %s", ident.Name)
		}
	})

	t.Run("int", func(t *testing.T) {
		expr, err := goToCUEExpr(42)
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.INT || lit.Value != "42" {
			t.Fatalf("expected INT 42, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("int8", func(t *testing.T) {
		expr, err := goToCUEExpr(int8(7))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.INT || lit.Value != "7" {
			t.Fatalf("expected INT 7, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("int16", func(t *testing.T) {
		expr, err := goToCUEExpr(int16(300))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.INT || lit.Value != "300" {
			t.Fatalf("expected INT 300, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("int32", func(t *testing.T) {
		expr, err := goToCUEExpr(int32(100000))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.INT || lit.Value != "100000" {
			t.Fatalf("expected INT 100000, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("int64", func(t *testing.T) {
		expr, err := goToCUEExpr(int64(9999999999))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.INT || lit.Value != "9999999999" {
			t.Fatalf("expected INT 9999999999, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("float32", func(t *testing.T) {
		expr, err := goToCUEExpr(float32(3.14))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.FLOAT {
			t.Fatalf("expected FLOAT token, got %v", lit.Kind)
		}
	})

	t.Run("float64", func(t *testing.T) {
		expr, err := goToCUEExpr(float64(2.718))
		if err != nil {
			t.Fatal(err)
		}
		lit := expr.(*ast.BasicLit)
		if lit.Kind != token.FLOAT || lit.Value != "2.718" {
			t.Fatalf("expected FLOAT 2.718, got %v %s", lit.Kind, lit.Value)
		}
	})

	t.Run("slice_any", func(t *testing.T) {
		expr, err := goToCUEExpr([]any{1, "two", true})
		if err != nil {
			t.Fatal(err)
		}
		list, ok := expr.(*ast.ListLit)
		if !ok {
			t.Fatalf("expected *ast.ListLit, got %T", expr)
		}
		if len(list.Elts) != 3 {
			t.Fatalf("expected 3 elements, got %d", len(list.Elts))
		}
	})

	t.Run("map_string_any", func(t *testing.T) {
		expr, err := goToCUEExpr(map[string]any{"a": 1, "b": "two"})
		if err != nil {
			t.Fatal(err)
		}
		s, ok := expr.(*ast.StructLit)
		if !ok {
			t.Fatalf("expected *ast.StructLit, got %T", expr)
		}
		if len(s.Elts) != 2 {
			t.Fatalf("expected 2 fields, got %d", len(s.Elts))
		}
		// Keys should be sorted
		f0 := s.Elts[0].(*ast.Field)
		f1 := s.Elts[1].(*ast.Field)
		if f0.Label.(*ast.Ident).Name != "a" || f1.Label.(*ast.Ident).Name != "b" {
			t.Fatalf("expected sorted keys a, b")
		}
	})

	t.Run("nested_structure", func(t *testing.T) {
		input := map[string]any{
			"list": []any{1, 2},
			"nested": map[string]any{
				"key": "val",
			},
		}
		expr, err := goToCUEExpr(input)
		if err != nil {
			t.Fatal(err)
		}
		s := expr.(*ast.StructLit)
		if len(s.Elts) != 2 {
			t.Fatalf("expected 2 fields, got %d", len(s.Elts))
		}
	})

	t.Run("arbitrary_slice_via_reflect", func(t *testing.T) {
		expr, err := goToCUEExpr([]int{10, 20, 30})
		if err != nil {
			t.Fatal(err)
		}
		list, ok := expr.(*ast.ListLit)
		if !ok {
			t.Fatalf("expected *ast.ListLit, got %T", expr)
		}
		if len(list.Elts) != 3 {
			t.Fatalf("expected 3 elements, got %d", len(list.Elts))
		}
	})

	t.Run("unsupported_type", func(t *testing.T) {
		type custom struct{}
		_, err := goToCUEExpr(custom{})
		if err == nil {
			t.Fatal("expected error for unsupported type")
		}
	})
}

func TestCueExprToGo(t *testing.T) {
	t.Run("basic_lit_string", func(t *testing.T) {
		expr := &ast.BasicLit{Kind: token.STRING, Value: `"hello"`}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != "hello" {
			t.Fatalf("expected hello, got %v", val)
		}
	})

	t.Run("basic_lit_int", func(t *testing.T) {
		expr := &ast.BasicLit{Kind: token.INT, Value: "42"}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != int64(42) {
			t.Fatalf("expected int64(42), got %v (%T)", val, val)
		}
	})

	t.Run("basic_lit_float", func(t *testing.T) {
		expr := &ast.BasicLit{Kind: token.FLOAT, Value: "3.14"}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != 3.14 {
			t.Fatalf("expected 3.14, got %v", val)
		}
	})

	t.Run("ident_true", func(t *testing.T) {
		expr := ast.NewIdent("true")
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != true {
			t.Fatalf("expected true, got %v", val)
		}
	})

	t.Run("ident_false", func(t *testing.T) {
		expr := ast.NewIdent("false")
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != false {
			t.Fatalf("expected false, got %v", val)
		}
	})

	t.Run("ident_null", func(t *testing.T) {
		expr := ast.NewIdent("null")
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != nil {
			t.Fatalf("expected nil, got %v", val)
		}
	})

	t.Run("ident_unsupported", func(t *testing.T) {
		expr := ast.NewIdent("foo")
		_, err := cueExprToGo(expr)
		if err == nil {
			t.Fatal("expected error for unsupported ident")
		}
	})

	t.Run("list_lit", func(t *testing.T) {
		expr := &ast.ListLit{
			Elts: []ast.Expr{
				&ast.BasicLit{Kind: token.INT, Value: "1"},
				&ast.BasicLit{Kind: token.STRING, Value: `"two"`},
			},
		}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		list, ok := val.([]any)
		if !ok {
			t.Fatalf("expected []any, got %T", val)
		}
		if len(list) != 2 {
			t.Fatalf("expected 2 elements, got %d", len(list))
		}
		if list[0] != int64(1) {
			t.Fatalf("expected int64(1), got %v", list[0])
		}
		if list[1] != "two" {
			t.Fatalf("expected two, got %v", list[1])
		}
	})

	t.Run("struct_lit", func(t *testing.T) {
		expr := &ast.StructLit{
			Elts: []ast.Decl{
				&ast.Field{
					Label: ast.NewIdent("name"),
					Value: &ast.BasicLit{Kind: token.STRING, Value: `"alice"`},
				},
				&ast.Field{
					Label: ast.NewIdent("age"),
					Value: &ast.BasicLit{Kind: token.INT, Value: "30"},
				},
			},
		}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		m, ok := val.(map[string]any)
		if !ok {
			t.Fatalf("expected map[string]any, got %T", val)
		}
		if m["name"] != "alice" {
			t.Fatalf("expected alice, got %v", m["name"])
		}
		if m["age"] != int64(30) {
			t.Fatalf("expected int64(30), got %v", m["age"])
		}
	})

	t.Run("unary_negate_int", func(t *testing.T) {
		expr := &ast.UnaryExpr{
			Op: token.SUB,
			X:  &ast.BasicLit{Kind: token.INT, Value: "5"},
		}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != int64(-5) {
			t.Fatalf("expected int64(-5), got %v (%T)", val, val)
		}
	})

	t.Run("unary_negate_float", func(t *testing.T) {
		expr := &ast.UnaryExpr{
			Op: token.SUB,
			X:  &ast.BasicLit{Kind: token.FLOAT, Value: "2.5"},
		}
		val, err := cueExprToGo(expr)
		if err != nil {
			t.Fatal(err)
		}
		if val != -2.5 {
			t.Fatalf("expected -2.5, got %v", val)
		}
	})

	t.Run("unary_unsupported_op", func(t *testing.T) {
		expr := &ast.UnaryExpr{
			Op: token.ADD,
			X:  &ast.BasicLit{Kind: token.INT, Value: "5"},
		}
		_, err := cueExprToGo(expr)
		if err == nil {
			t.Fatal("expected error for unsupported unary op")
		}
	})

	t.Run("unary_negate_non_numeric", func(t *testing.T) {
		expr := &ast.UnaryExpr{
			Op: token.SUB,
			X:  &ast.BasicLit{Kind: token.STRING, Value: `"abc"`},
		}
		_, err := cueExprToGo(expr)
		if err == nil {
			t.Fatal("expected error for negating non-numeric")
		}
	})

	t.Run("unsupported_expr_type", func(t *testing.T) {
		expr := &ast.SelectorExpr{
			X:   ast.NewIdent("foo"),
			Sel: ast.NewIdent("bar"),
		}
		_, err := cueExprToGo(expr)
		if err == nil {
			t.Fatal("expected error for unsupported expr type")
		}
	})
}

func TestFormatFloat(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  string
	}{
		{"with_decimal", 3.14, "3.14"},
		{"whole_number", 5.0, "5.0"},
		{"zero", 0.0, "0.0"},
		{"negative", -1.5, "-1.5"},
		{"large_whole", 1000.0, "1000.0"},
		{"small_fraction", 0.001, "0.001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatFloat(tt.input)
			if got != tt.want {
				t.Fatalf("formatFloat(%v) = %q, want %q", tt.input, got, tt.want)
			}
			// Verify decimal point always present
			hasDot := false
			for _, c := range got {
				if c == '.' {
					hasDot = true
					break
				}
			}
			if !hasDot {
				t.Fatalf("formatFloat(%v) = %q, missing decimal point", tt.input, got)
			}
		})
	}
}

func TestCueValueToGo(t *testing.T) {
	ctx := cuecontext.New()

	t.Run("string", func(t *testing.T) {
		v := ctx.CompileString(`"hello"`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		if got != "hello" {
			t.Fatalf("expected hello, got %v", got)
		}
	})

	t.Run("bool", func(t *testing.T) {
		v := ctx.CompileString(`true`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		if got != true {
			t.Fatalf("expected true, got %v", got)
		}
	})

	t.Run("int", func(t *testing.T) {
		v := ctx.CompileString(`42`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		if got != int64(42) {
			t.Fatalf("expected int64(42), got %v (%T)", got, got)
		}
	})

	t.Run("float", func(t *testing.T) {
		v := ctx.CompileString(`3.14`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		f, ok := got.(float64)
		if !ok {
			t.Fatalf("expected float64, got %T", got)
		}
		if math.Abs(f-3.14) > 1e-9 {
			t.Fatalf("expected 3.14, got %v", f)
		}
	})

	t.Run("null", func(t *testing.T) {
		v := ctx.CompileString(`null`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Fatalf("expected nil, got %v", got)
		}
	})

	t.Run("list", func(t *testing.T) {
		v := ctx.CompileString(`[1, 2, 3]`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		list, ok := got.([]any)
		if !ok {
			t.Fatalf("expected []any, got %T", got)
		}
		if len(list) != 3 {
			t.Fatalf("expected 3 elements, got %d", len(list))
		}
		for i, want := range []int64{1, 2, 3} {
			if list[i] != want {
				t.Fatalf("element %d: expected %d, got %v", i, want, list[i])
			}
		}
	})

	t.Run("struct", func(t *testing.T) {
		v := ctx.CompileString(`{name: "alice", age: 30}`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		m, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("expected map[string]any, got %T", got)
		}
		if m["name"] != "alice" {
			t.Fatalf("expected alice, got %v", m["name"])
		}
		if m["age"] != int64(30) {
			t.Fatalf("expected int64(30), got %v", m["age"])
		}
	})

	t.Run("number_kind_as_int", func(t *testing.T) {
		// Plain integer literal in CUE may resolve as NumberKind or IntKind
		v := ctx.CompileString(`100`)
		got, err := cueValueToGo(v)
		if err != nil {
			t.Fatal(err)
		}
		if got != int64(100) {
			t.Fatalf("expected int64(100), got %v (%T)", got, got)
		}
	})
}

func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input any
	}{
		{"string", "hello"},
		{"int", 42},
		{"bool_true", true},
		{"bool_false", false},
		{"nil", nil},
		{"float", 3.14},
		{"list", []any{int64(1), "two", true}},
		{"map", map[string]any{"a": int64(1), "b": "two"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := goToCUEExpr(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := cueExprToGo(expr)
			if err != nil {
				t.Fatal(err)
			}
			// int goes through as int (not int64), so normalize
			if v, ok := tt.input.(int); ok {
				if got != int64(v) {
					t.Fatalf("round-trip mismatch: input=%v got=%v", tt.input, got)
				}
				return
			}
			if v, ok := tt.input.(float64); ok {
				gotF, ok2 := got.(float64)
				if !ok2 || math.Abs(gotF-v) > 1e-9 {
					t.Fatalf("round-trip mismatch: input=%v got=%v", tt.input, got)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.input) {
				t.Fatalf("round-trip mismatch: input=%v got=%v", tt.input, got)
			}
		})
	}
}

func TestGoToCUEExprJSONNumber(t *testing.T) {
	intExpr, err := goToCUEExpr(json.Number("1"))
	if err != nil {
		t.Fatalf("int json.Number: %v", err)
	}
	if lit, ok := intExpr.(*ast.BasicLit); !ok || lit.Kind != token.INT || lit.Value != "1" {
		t.Errorf("json.Number(\"1\") => %#v, want INT 1", intExpr)
	}
	floatExpr, err := goToCUEExpr(json.Number("1.5"))
	if err != nil {
		t.Fatalf("float json.Number: %v", err)
	}
	if lit, ok := floatExpr.(*ast.BasicLit); !ok || lit.Kind != token.FLOAT || lit.Value != "1.5" {
		t.Errorf("json.Number(\"1.5\") => %#v, want FLOAT 1.5", floatExpr)
	}
}
