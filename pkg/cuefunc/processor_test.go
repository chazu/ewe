package cuefunc

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"cuelang.org/go/cue"
)

func TestProcessorBasicStringFunction(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	proc := NewProcessor(reg)

	src := `
greeting: op.#Uppercase & { args: ["hello"] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	result, err := val.LookupPath(cue.ParsePath("greeting.result")).String()
	if err != nil {
		t.Fatalf("lookup greeting.result: %v", err)
	}
	if result != "HELLO" {
		t.Errorf("greeting.result = %q, want %q", result, "HELLO")
	}
}

func TestProcessorMathFunction(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))
	proc := NewProcessor(reg)

	src := `
sum: op.#Add & { args: [2, 3] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	r, err := val.LookupPath(cue.ParsePath("sum.result")).Float64()
	if err != nil {
		t.Fatalf("lookup sum.result: %v", err)
	}
	if r != 5.0 {
		t.Errorf("sum.result = %v, want %v", r, 5.0)
	}
}

func TestProcessorMultipleFunctions(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	reg.MustRegister(MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))
	proc := NewProcessor(reg)

	src := `
greeting: op.#Uppercase & { args: ["world"] }
sum:      op.#Add & { args: [10, 20] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	s, err := val.LookupPath(cue.ParsePath("greeting.result")).String()
	if err != nil {
		t.Fatalf("lookup greeting.result: %v", err)
	}
	if s != "WORLD" {
		t.Errorf("greeting.result = %q, want %q", s, "WORLD")
	}

	f, err := val.LookupPath(cue.ParsePath("sum.result")).Float64()
	if err != nil {
		t.Fatalf("lookup sum.result: %v", err)
	}
	if f != 30.0 {
		t.Errorf("sum.result = %v, want %v", f, 30.0)
	}
}

func TestProcessorUnknownFunction(t *testing.T) {
	reg := NewRegistry()
	proc := NewProcessor(reg)

	src := `
x: op.#Unknown & { args: ["hello"] }
`
	_, err := proc.ProcessSource(context.Background(), src)
	if err == nil {
		t.Fatal("expected error for unknown function, got nil")
	}
	if !strings.Contains(err.Error(), "unknown function") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "unknown function")
	}
}

func TestProcessorCustomPackageName(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Func", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	proc := NewProcessorWithPackage(reg, "myop")

	src := `
x: myop.#Func & { args: ["test"] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	result, err := val.LookupPath(cue.ParsePath("x.result")).String()
	if err != nil {
		t.Fatalf("lookup x.result: %v", err)
	}
	if result != "TEST" {
		t.Errorf("x.result = %q, want %q", result, "TEST")
	}
}

func TestProcessorNonFunctionBinaryExprPreserved(t *testing.T) {
	reg := NewRegistry()
	proc := NewProcessor(reg)

	src := `
x: 1 + 2
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	n, err := val.LookupPath(cue.ParsePath("x")).Int64()
	if err != nil {
		t.Fatalf("lookup x: %v", err)
	}
	if n != 3 {
		t.Errorf("x = %d, want %d", n, 3)
	}
}

func TestProcessorFunctionExecutionError(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Fail", func(s string) (string, error) {
		return "", fmt.Errorf("something went wrong")
	}))
	proc := NewProcessor(reg)

	src := `
x: op.#Fail & { args: ["input"] }
`
	_, err := proc.ProcessSource(context.Background(), src)
	if err == nil {
		t.Fatal("expected error from function execution, got nil")
	}
	if !strings.Contains(err.Error(), "something went wrong") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "something went wrong")
	}
}

func TestProcessorProcessFile(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	proc := NewProcessor(reg)

	tmpFile, err := os.CreateTemp("", "ewe-test-*.cue")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	content := `greeting: op.#Uppercase & { args: ["hello"] }
`
	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	tmpFile.Close()

	val, err := proc.ProcessFile(context.Background(), tmpFile.Name())
	if err != nil {
		t.Fatalf("ProcessFile failed: %v", err)
	}

	result, err := val.LookupPath(cue.ParsePath("greeting.result")).String()
	if err != nil {
		t.Fatalf("lookup greeting.result: %v", err)
	}
	if result != "HELLO" {
		t.Errorf("greeting.result = %q, want %q", result, "HELLO")
	}
}

func TestProcessorProcessFileNonexistent(t *testing.T) {
	reg := NewRegistry()
	proc := NewProcessor(reg)

	_, err := proc.ProcessFile(context.Background(), "/nonexistent/path/file.cue")
	if err == nil {
		t.Fatal("expected error for nonexistent file, got nil")
	}
}

func TestProcessorInvalidCUESource(t *testing.T) {
	reg := NewRegistry()
	proc := NewProcessor(reg)

	_, err := proc.ProcessSource(context.Background(), `{{{not valid cue!!!`)
	if err == nil {
		t.Fatal("expected parse error for invalid CUE, got nil")
	}
}

func TestProcessorStringsFuncVariadic(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, "-"), nil
	}))
	proc := NewProcessor(reg)

	src := `
x: op.#Concat & { args: ["a", "b", "c"] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	result, err := val.LookupPath(cue.ParsePath("x.result")).String()
	if err != nil {
		t.Fatalf("lookup x.result: %v", err)
	}
	if result != "a-b-c" {
		t.Errorf("x.result = %q, want %q", result, "a-b-c")
	}
}

func TestProcessorMultiPassChainedCalls(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	reg.MustRegister(StringFunc("#Reverse", func(s string) (string, error) {
		runes := []rune(s)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}))
	proc := NewProcessor(reg)

	src := `
greeting: op.#Uppercase & { args: ["hello"] }
reversed: op.#Reverse & { args: [greeting.result] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	g, err := val.LookupPath(cue.ParsePath("greeting.result")).String()
	if err != nil {
		t.Fatalf("lookup greeting.result: %v", err)
	}
	if g != "HELLO" {
		t.Errorf("greeting.result = %q, want %q", g, "HELLO")
	}

	r, err := val.LookupPath(cue.ParsePath("reversed.result")).String()
	if err != nil {
		t.Fatalf("lookup reversed.result: %v", err)
	}
	if r != "OLLEH" {
		t.Errorf("reversed.result = %q, want %q", r, "OLLEH")
	}
}

func TestProcessorMultiPassThreeDeep(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	reg.MustRegister(StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, ""), nil
	}))
	reg.MustRegister(StringFunc("#Reverse", func(s string) (string, error) {
		runes := []rune(s)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}))
	proc := NewProcessor(reg)

	// Three levels: uppercase -> concat with prefix -> reverse
	src := `
step1: op.#Uppercase & { args: ["hello"] }
step2: op.#Concat & { args: ["prefix-", step1.result] }
step3: op.#Reverse & { args: [step2.result] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	s1, _ := val.LookupPath(cue.ParsePath("step1.result")).String()
	if s1 != "HELLO" {
		t.Errorf("step1.result = %q, want %q", s1, "HELLO")
	}

	s2, _ := val.LookupPath(cue.ParsePath("step2.result")).String()
	if s2 != "prefix-HELLO" {
		t.Errorf("step2.result = %q, want %q", s2, "prefix-HELLO")
	}

	s3, _ := val.LookupPath(cue.ParsePath("step3.result")).String()
	if s3 != "OLLEH-xiferp" {
		t.Errorf("step3.result = %q, want %q", s3, "OLLEH-xiferp")
	}
}

func TestProcessorMultiPassNoProgress(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(StringFunc("#Func", func(s string) (string, error) {
		return s, nil
	}))
	proc := NewProcessor(reg)

	// Both reference each other's results — circular, can never resolve
	src := `
a: op.#Func & { args: [b.result] }
b: op.#Func & { args: [a.result] }
`
	_, err := proc.ProcessSource(context.Background(), src)
	if err == nil {
		t.Fatal("expected error for circular dependency, got nil")
	}
	if !strings.Contains(err.Error(), "no progress") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "no progress")
	}
}
