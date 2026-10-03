package cuefunc

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"cuelang.org/go/cue"
)

func TestRegisterFuncSimpleStringToString(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	})
	if err != nil {
		t.Fatalf("RegisterFunc failed: %v", err)
	}

	fn, ok := reg.Get("#Upper")
	if !ok {
		t.Fatal("function not found after RegisterFunc")
	}
	if fn.ResultType != TypeString {
		t.Errorf("ResultType = %v, want TypeString", fn.ResultType)
	}
	if len(fn.ParamTypes) != 1 || fn.ParamTypes[0] != TypeString {
		t.Errorf("ParamTypes = %v, want [TypeString]", fn.ParamTypes)
	}

	result, err := fn.Execute(context.Background(), []any{"hello"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if result != "HELLO" {
		t.Errorf("result = %q, want %q", result, "HELLO")
	}
}

func TestRegisterFuncWithContext(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#CtxFunc", func(ctx context.Context, s string) (string, error) {
		return "got:" + s, nil
	})
	if err != nil {
		t.Fatalf("RegisterFunc failed: %v", err)
	}

	fn, _ := reg.Get("#CtxFunc")
	if len(fn.ParamTypes) != 1 || fn.ParamTypes[0] != TypeString {
		t.Errorf("ParamTypes = %v, want [TypeString] (context should be excluded)", fn.ParamTypes)
	}

	result, err := fn.Execute(context.Background(), []any{"test"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if result != "got:test" {
		t.Errorf("result = %q, want %q", result, "got:test")
	}
}

func TestRegisterFuncTwoInts(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#Add", func(a, b int) (int, error) {
		return a + b, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	fn, _ := reg.Get("#Add")
	if len(fn.ParamTypes) != 2 || fn.ParamTypes[0] != TypeInt || fn.ParamTypes[1] != TypeInt {
		t.Errorf("ParamTypes = %v, want [TypeInt, TypeInt]", fn.ParamTypes)
	}
	if fn.ResultType != TypeInt {
		t.Errorf("ResultType = %v, want TypeInt", fn.ResultType)
	}

	// CUE sends int64, should be converted to int
	result, err := fn.Execute(context.Background(), []any{int64(3), int64(4)})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if result != 7 {
		t.Errorf("result = %v, want 7", result)
	}
}

func TestRegisterFuncFloats(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Mul", func(a, b float64) (float64, error) {
		return a * b, nil
	})

	fn, _ := reg.Get("#Mul")
	result, err := fn.Execute(context.Background(), []any{2.5, 4.0})
	if err != nil {
		t.Fatal(err)
	}
	if result != 10.0 {
		t.Errorf("result = %v, want 10.0", result)
	}
}

func TestRegisterFuncVariadic(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#Join", func(parts ...string) (string, error) {
		return strings.Join(parts, "-"), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	fn, _ := reg.Get("#Join")
	if !fn.Variadic {
		t.Error("expected Variadic = true")
	}
	if len(fn.ParamTypes) != 1 || fn.ParamTypes[0] != TypeString {
		t.Errorf("ParamTypes = %v, want [TypeString]", fn.ParamTypes)
	}

	result, err := fn.Execute(context.Background(), []any{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "a-b-c" {
		t.Errorf("result = %q, want %q", result, "a-b-c")
	}
}

func TestRegisterFuncVariadicWithContext(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#CtxJoin", func(ctx context.Context, parts ...string) (string, error) {
		return strings.Join(parts, "+"), nil
	})

	fn, _ := reg.Get("#CtxJoin")
	if !fn.Variadic {
		t.Error("expected Variadic = true")
	}

	result, err := fn.Execute(context.Background(), []any{"x", "y"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "x+y" {
		t.Errorf("result = %q, want %q", result, "x+y")
	}
}

func TestRegisterFuncMixedFixedAndVariadic(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Format", func(format string, args ...string) (string, error) {
		return fmt.Sprintf("fmt=%s args=%v", format, args), nil
	})

	fn, _ := reg.Get("#Format")
	if !fn.Variadic {
		t.Error("expected Variadic = true")
	}
	if len(fn.ParamTypes) != 2 {
		t.Fatalf("ParamTypes len = %d, want 2", len(fn.ParamTypes))
	}

	result, err := fn.Execute(context.Background(), []any{"hello", "a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	expected := "fmt=hello args=[a b]"
	if result != expected {
		t.Errorf("result = %q, want %q", result, expected)
	}
}

func TestRegisterFuncBool(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Not", func(b bool) (bool, error) {
		return !b, nil
	})

	fn, _ := reg.Get("#Not")
	if fn.ParamTypes[0] != TypeBool || fn.ResultType != TypeBool {
		t.Errorf("types: params=%v result=%v", fn.ParamTypes, fn.ResultType)
	}

	result, err := fn.Execute(context.Background(), []any{true})
	if err != nil {
		t.Fatal(err)
	}
	if result != false {
		t.Errorf("result = %v, want false", result)
	}
}

func TestRegisterFuncReturnsError(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Fail", func(s string) (string, error) {
		return "", fmt.Errorf("boom")
	})

	fn, _ := reg.Get("#Fail")
	_, err := fn.Execute(context.Background(), []any{"x"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("expected boom error, got: %v", err)
	}
}

func TestRegisterFuncWrongArgCount(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Add", func(a, b int) (int, error) {
		return a + b, nil
	})

	fn, _ := reg.Get("#Add")
	_, err := fn.Execute(context.Background(), []any{int64(1)})
	if err == nil {
		t.Fatal("expected error for wrong arg count")
	}
}

func TestRegisterFuncWrongArgType(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	})

	fn, _ := reg.Get("#Upper")
	_, err := fn.Execute(context.Background(), []any{[]int{1, 2}})
	if err == nil {
		t.Fatal("expected error for wrong arg type")
	}
}

func TestRegisterFuncNotAFunction(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#Bad", "not a function")
	if err == nil {
		t.Fatal("expected error for non-function")
	}
}

func TestRegisterFuncBadReturnSignature(t *testing.T) {
	reg := NewRegistry()
	err := reg.RegisterFunc("#Bad", func(s string) string {
		return s
	})
	if err == nil {
		t.Fatal("expected error for bad return signature")
	}
}

func TestMustRegisterFuncPanics(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#X", func() (int, error) { return 0, nil })

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on duplicate")
		}
	}()
	reg.MustRegisterFunc("#X", func() (int, error) { return 0, nil })
}

func TestRegisterFuncNumericConversion(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#ToInt32", func(n int32) (int32, error) {
		return n * 2, nil
	})

	fn, _ := reg.Get("#ToInt32")
	// CUE sends int64, should convert to int32
	result, err := fn.Execute(context.Background(), []any{int64(5)})
	if err != nil {
		t.Fatal(err)
	}
	if result != int32(10) {
		t.Errorf("result = %v (%T), want int32(10)", result, result)
	}
}

func TestRegisterFuncEndToEnd(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Double", func(n int) (int, error) {
		return n * 2, nil
	})

	proc := NewProcessor(reg)
	val, err := proc.ProcessSource(context.Background(), `
x: op.#Double & { args: [21] }
`)
	if err != nil {
		t.Fatal(err)
	}

	n, err := val.LookupPath(cue.ParsePath("x.result")).Int64()
	if err != nil {
		t.Fatal(err)
	}
	if n != 42 {
		t.Errorf("x.result = %d, want 42", n)
	}
}
