package cuefunc

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestCUETypeString(t *testing.T) {
	tests := []struct {
		typ  CUEType
		want string
	}{
		{TypeAny, "_"},
		{TypeString, "string"},
		{TypeInt, "int"},
		{TypeFloat, "float"},
		{TypeNumber, "number"},
		{TypeBool, "bool"},
		{TypeBytes, "bytes"},
		{TypeList, "[...]"},
		{TypeStruct, "{...}"},
		{CUEType(999), "_"}, // unknown defaults to _
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := tt.typ.String()
			if got != tt.want {
				t.Errorf("CUEType(%d).String() = %q, want %q", tt.typ, got, tt.want)
			}
		})
	}
}

func TestStringFunc(t *testing.T) {
	fn := StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	})

	if fn.Name != "#Upper" {
		t.Errorf("Name = %q, want %q", fn.Name, "#Upper")
	}
	if len(fn.ParamTypes) != 1 || fn.ParamTypes[0] != TypeString {
		t.Errorf("ParamTypes = %v, want [TypeString]", fn.ParamTypes)
	}
	if fn.ResultType != TypeString {
		t.Errorf("ResultType = %v, want TypeString", fn.ResultType)
	}
	if fn.Variadic {
		t.Error("Variadic should be false")
	}

	result, err := fn.Execute(context.Background(), []any{"hello"})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != "HELLO" {
		t.Errorf("Execute result = %q, want %q", result, "HELLO")
	}
}

func TestStringFuncError(t *testing.T) {
	fn := StringFunc("#Fail", func(s string) (string, error) {
		return "", fmt.Errorf("intentional error")
	})

	_, err := fn.Execute(context.Background(), []any{"input"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "intentional error") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "intentional error")
	}
}

func TestStringFuncWrongArgCount(t *testing.T) {
	fn := StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	})

	_, err := fn.Execute(context.Background(), []any{})
	if err == nil {
		t.Fatal("expected error for 0 args, got nil")
	}

	_, err = fn.Execute(context.Background(), []any{"a", "b"})
	if err == nil {
		t.Fatal("expected error for 2 args, got nil")
	}
}

func TestStringFuncWrongArgType(t *testing.T) {
	fn := StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	})

	_, err := fn.Execute(context.Background(), []any{42})
	if err == nil {
		t.Fatal("expected error for int arg, got nil")
	}
	if !strings.Contains(err.Error(), "must be a string") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "must be a string")
	}
}

func TestStringsFunc(t *testing.T) {
	fn := StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, "-"), nil
	})

	if fn.Name != "#Concat" {
		t.Errorf("Name = %q, want %q", fn.Name, "#Concat")
	}
	if len(fn.ParamTypes) != 1 || fn.ParamTypes[0] != TypeString {
		t.Errorf("ParamTypes = %v, want [TypeString]", fn.ParamTypes)
	}
	if fn.ResultType != TypeString {
		t.Errorf("ResultType = %v, want TypeString", fn.ResultType)
	}
	if !fn.Variadic {
		t.Error("Variadic should be true")
	}

	// Single arg
	result, err := fn.Execute(context.Background(), []any{"hello"})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != "hello" {
		t.Errorf("Execute result = %q, want %q", result, "hello")
	}

	// Multiple args
	result, err = fn.Execute(context.Background(), []any{"a", "b", "c"})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != "a-b-c" {
		t.Errorf("Execute result = %q, want %q", result, "a-b-c")
	}
}

func TestStringsFuncNoArgs(t *testing.T) {
	fn := StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, ""), nil
	})

	_, err := fn.Execute(context.Background(), []any{})
	if err == nil {
		t.Fatal("expected error for 0 args, got nil")
	}
}

func TestStringsFuncWrongArgType(t *testing.T) {
	fn := StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, ""), nil
	})

	_, err := fn.Execute(context.Background(), []any{"ok", 42, "also ok"})
	if err == nil {
		t.Fatal("expected error for non-string arg, got nil")
	}
	if !strings.Contains(err.Error(), "must be a string") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "must be a string")
	}
}

func TestMathFunc(t *testing.T) {
	fn := MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	})

	if fn.Name != "#Add" {
		t.Errorf("Name = %q, want %q", fn.Name, "#Add")
	}
	if len(fn.ParamTypes) != 2 || fn.ParamTypes[0] != TypeNumber || fn.ParamTypes[1] != TypeNumber {
		t.Errorf("ParamTypes = %v, want [TypeNumber, TypeNumber]", fn.ParamTypes)
	}
	if fn.ResultType != TypeNumber {
		t.Errorf("ResultType = %v, want TypeNumber", fn.ResultType)
	}
	if fn.Variadic {
		t.Error("Variadic should be false")
	}

	// float64 args
	result, err := fn.Execute(context.Background(), []any{2.5, 3.5})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != 6.0 {
		t.Errorf("Execute result = %v, want %v", result, 6.0)
	}

	// int args (should be auto-converted)
	result, err = fn.Execute(context.Background(), []any{10, 20})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != 30.0 {
		t.Errorf("Execute result = %v, want %v", result, 30.0)
	}

	// mixed int and float
	result, err = fn.Execute(context.Background(), []any{int64(5), 2.5})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result != 7.5 {
		t.Errorf("Execute result = %v, want %v", result, 7.5)
	}
}

func TestMathFuncWrongArgCount(t *testing.T) {
	fn := MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	})

	_, err := fn.Execute(context.Background(), []any{1.0})
	if err == nil {
		t.Fatal("expected error for 1 arg, got nil")
	}

	_, err = fn.Execute(context.Background(), []any{1.0, 2.0, 3.0})
	if err == nil {
		t.Fatal("expected error for 3 args, got nil")
	}
}

func TestMathFuncWrongArgType(t *testing.T) {
	fn := MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	})

	_, err := fn.Execute(context.Background(), []any{"not a number", 2.0})
	if err == nil {
		t.Fatal("expected error for string arg, got nil")
	}
	if !strings.Contains(err.Error(), "expected numeric type") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "expected numeric type")
	}
}

func TestMathFuncReturnsError(t *testing.T) {
	fn := MathFunc("#Div", func(a, b float64) (float64, error) {
		if b == 0 {
			return 0, fmt.Errorf("division by zero")
		}
		return a / b, nil
	})

	_, err := fn.Execute(context.Background(), []any{1.0, 0.0})
	if err == nil {
		t.Fatal("expected error for division by zero, got nil")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "division by zero")
	}
}
