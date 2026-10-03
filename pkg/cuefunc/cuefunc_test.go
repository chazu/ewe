package cuefunc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
)

func TestProcessSource_MultipleFunctionTypes(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	reg.MustRegister(StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, ""), nil
	}))

	reg.MustRegister(MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))

	src := `
import "op"

greeting: op.#Uppercase & { args: ["hello world"] }
fullname: op.#Concat & { args: ["Jane", " ", "Doe"] }
sum: op.#Add & { args: [10, 20] }
`

	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	// Check greeting result
	greetingResult := val.LookupPath(cue.ParsePath("greeting.result"))
	if greetingResult.Err() != nil {
		t.Fatalf("lookup greeting.result: %v", greetingResult.Err())
	}
	gs, err := greetingResult.String()
	if err != nil {
		t.Fatalf("greeting.result string: %v", err)
	}
	if gs != "HELLO WORLD" {
		t.Errorf("greeting.result = %q, want %q", gs, "HELLO WORLD")
	}

	// Check fullname result
	fullnameResult := val.LookupPath(cue.ParsePath("fullname.result"))
	if fullnameResult.Err() != nil {
		t.Fatalf("lookup fullname.result: %v", fullnameResult.Err())
	}
	fs, err := fullnameResult.String()
	if err != nil {
		t.Fatalf("fullname.result string: %v", err)
	}
	if fs != "Jane Doe" {
		t.Errorf("fullname.result = %q, want %q", fs, "Jane Doe")
	}

	// Check sum result
	sumResult := val.LookupPath(cue.ParsePath("sum.result"))
	if sumResult.Err() != nil {
		t.Fatalf("lookup sum.result: %v", sumResult.Err())
	}
	sf, err := sumResult.Float64()
	if err != nil {
		t.Fatalf("sum.result float64: %v", err)
	}
	if sf != 30.0 {
		t.Errorf("sum.result = %f, want 30.0", sf)
	}
}

func TestProcessFile(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	dir := t.TempDir()
	fp := filepath.Join(dir, "test.cue")

	content := `
import "op"

msg: op.#Uppercase & { args: ["hello"] }
`
	if err := os.WriteFile(fp, []byte(content), 0644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	ctx := context.Background()
	val, err := ProcessFile(ctx, reg, fp)
	if err != nil {
		t.Fatalf("ProcessFile failed: %v", err)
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

func TestProcessSource_StructPreservedAlongsideFunctionResults(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	src := `
import "op"

name: "Alice"
age: 30
active: true
greeting: op.#Uppercase & { args: ["hello"] }
`

	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	// Verify plain string field
	nameVal := val.LookupPath(cue.ParsePath("name"))
	if nameVal.Err() != nil {
		t.Fatalf("lookup name: %v", nameVal.Err())
	}
	name, err := nameVal.String()
	if err != nil {
		t.Fatalf("name string: %v", err)
	}
	if name != "Alice" {
		t.Errorf("name = %q, want %q", name, "Alice")
	}

	// Verify plain int field
	ageVal := val.LookupPath(cue.ParsePath("age"))
	if ageVal.Err() != nil {
		t.Fatalf("lookup age: %v", ageVal.Err())
	}
	age, err := ageVal.Int64()
	if err != nil {
		t.Fatalf("age int64: %v", err)
	}
	if age != 30 {
		t.Errorf("age = %d, want 30", age)
	}

	// Verify plain bool field
	activeVal := val.LookupPath(cue.ParsePath("active"))
	if activeVal.Err() != nil {
		t.Fatalf("lookup active: %v", activeVal.Err())
	}
	active, err := activeVal.Bool()
	if err != nil {
		t.Fatalf("active bool: %v", err)
	}
	if !active {
		t.Errorf("active = false, want true")
	}

	// Verify function result still works
	greetingResult := val.LookupPath(cue.ParsePath("greeting.result"))
	if greetingResult.Err() != nil {
		t.Fatalf("lookup greeting.result: %v", greetingResult.Err())
	}
	gs, err := greetingResult.String()
	if err != nil {
		t.Fatalf("greeting.result string: %v", err)
	}
	if gs != "HELLO" {
		t.Errorf("greeting.result = %q, want %q", gs, "HELLO")
	}
}
