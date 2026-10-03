package cuefunc

import (
	"context"
	"strings"
	"testing"

	"cuelang.org/go/cue"
)

func TestSmokeNewProcessorNotNil(t *testing.T) {
	reg := NewRegistry()
	p := NewProcessor(reg)
	if p == nil {
		t.Fatal("NewProcessor returned nil")
	}
}

func TestSmokeEmptyCUE(t *testing.T) {
	reg := NewRegistry()
	ctx := context.Background()
	_, err := ProcessSource(ctx, reg, "")
	if err != nil {
		t.Fatalf("ProcessSource on empty CUE failed: %v", err)
	}
}

func TestSmokeNoFunctionsInSource(t *testing.T) {
	reg := NewRegistry()
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, "x: 42")
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}
	x := val.LookupPath(cue.ParsePath("x"))
	if x.Err() != nil {
		t.Fatalf("lookup x: %v", x.Err())
	}
	n, err := x.Int64()
	if err != nil {
		t.Fatalf("x int64: %v", err)
	}
	if n != 42 {
		t.Errorf("x = %d, want 42", n)
	}
}

func TestSmokeStringFuncRoundTrip(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	src := `
import "op"

msg: op.#Upper & { args: ["hello"] }
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}
	result := val.LookupPath(cue.ParsePath("msg.result"))
	if result.Err() != nil {
		t.Fatalf("lookup msg.result: %v", result.Err())
	}
	s, err := result.String()
	if err != nil {
		t.Fatalf("msg.result string: %v", err)
	}
	if s != "HELLO" {
		t.Errorf("msg.result = %q, want %q", s, "HELLO")
	}
}

func TestSmokeMathFuncRoundTrip(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))

	src := `
import "op"

sum: op.#Add & { args: [3, 7] }
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}
	result := val.LookupPath(cue.ParsePath("sum.result"))
	if result.Err() != nil {
		t.Fatalf("lookup sum.result: %v", result.Err())
	}
	f, err := result.Float64()
	if err != nil {
		t.Fatalf("sum.result float64: %v", err)
	}
	if f != 10.0 {
		t.Errorf("sum.result = %f, want 10.0", f)
	}
}

func TestSmokeRegistryEmpty(t *testing.T) {
	reg := NewRegistry()
	funcs := reg.List()
	if len(funcs) != 0 {
		t.Errorf("NewRegistry().List() returned %d functions, want 0", len(funcs))
	}
}

func TestSmokeRegistryRoundTrip(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Echo", func(s string) (string, error) {
		return s, nil
	}))

	f, ok := reg.Get("#Echo")
	if !ok {
		t.Fatal("Get(#Echo) returned false")
	}
	if f.Name != "#Echo" {
		t.Errorf("function name = %q, want %q", f.Name, "#Echo")
	}
}

func TestSmokeProcessSourceConvenienceFunc(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Lower", func(s string) (string, error) {
		return strings.ToLower(s), nil
	}))

	src := `
import "op"

out: op.#Lower & { args: ["WORLD"] }
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}
	result := val.LookupPath(cue.ParsePath("out.result"))
	if result.Err() != nil {
		t.Fatalf("lookup out.result: %v", result.Err())
	}
	s, err := result.String()
	if err != nil {
		t.Fatalf("out.result string: %v", err)
	}
	if s != "world" {
		t.Errorf("out.result = %q, want %q", s, "world")
	}
}

func TestSmokeReflectFuncRoundTrip(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegisterFunc("#Repeat", func(s string, n int) (string, error) {
		return strings.Repeat(s, n), nil
	})

	src := `
import "op"

out: op.#Repeat & { args: ["ab", 3] }
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}
	result := val.LookupPath(cue.ParsePath("out.result"))
	if result.Err() != nil {
		t.Fatalf("lookup out.result: %v", result.Err())
	}
	s, err := result.String()
	if err != nil {
		t.Fatalf("out.result string: %v", err)
	}
	if s != "ababab" {
		t.Errorf("out.result = %q, want %q", s, "ababab")
	}
}

func TestSmokeMultiPassSmoke(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	reg.MustRegister(StringFunc("#Lower", func(s string) (string, error) {
		return strings.ToLower(s), nil
	}))

	src := `
import "op"

a: op.#Upper & { args: ["hello"] }
b: op.#Lower & { args: ["WORLD"] }
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	aResult := val.LookupPath(cue.ParsePath("a.result"))
	if aResult.Err() != nil {
		t.Fatalf("lookup a.result: %v", aResult.Err())
	}
	aStr, err := aResult.String()
	if err != nil {
		t.Fatalf("a.result string: %v", err)
	}
	if aStr != "HELLO" {
		t.Errorf("a.result = %q, want %q", aStr, "HELLO")
	}

	bResult := val.LookupPath(cue.ParsePath("b.result"))
	if bResult.Err() != nil {
		t.Fatalf("lookup b.result: %v", bResult.Err())
	}
	bStr, err := bResult.String()
	if err != nil {
		t.Fatalf("b.result string: %v", err)
	}
	if bStr != "world" {
		t.Errorf("b.result = %q, want %q", bStr, "world")
	}
}
