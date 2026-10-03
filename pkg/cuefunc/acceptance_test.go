package cuefunc

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"cuelang.org/go/cue"
)

// TestAcceptanceFullWorkflow registers multiple functions (StringFunc, MathFunc,
// RegisterFunc) and processes CUE that uses all of them, verifying all results.
func TestAcceptanceFullWorkflow(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	reg.MustRegister(MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))
	reg.MustRegisterFunc("#Repeat", func(s string, n int) (string, error) {
		return strings.Repeat(s, n), nil
	})

	src := `
import "op"

greeting: op.#Upper & {
	args: ["hello world"]
}

sum: op.#Add & {
	args: [10, 25]
}

repeated: op.#Repeat & {
	args: ["ha", 3]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEString(t, val, "greeting.result", "HELLO WORLD")
	assertCUEFloat(t, val, "sum.result", 35.0)
	assertCUEString(t, val, "repeated.result", "hahaha")
}

// TestAcceptanceChainedTransformations tests a three-step pipeline where each
// step feeds into the next via step.result references.
func TestAcceptanceChainedTransformations(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Lower", func(s string) (string, error) {
		return strings.ToLower(s), nil
	}))
	reg.MustRegister(StringFunc("#Trim", func(s string) (string, error) {
		return strings.TrimSpace(s), nil
	}))
	reg.MustRegister(StringFunc("#Hash", func(s string) (string, error) {
		h := sha256.Sum256([]byte(s))
		return fmt.Sprintf("%x", h[:8]), nil
	}))

	src := `
import "op"

step1: op.#Lower & {
	args: ["  HELLO WORLD  "]
}

step2: op.#Trim & {
	args: [step1.result]
}

step3: op.#Hash & {
	args: [step2.result]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	// step1 lowercases: "  hello world  "
	assertCUEString(t, val, "step1.result", "  hello world  ")

	// step2 trims: "hello world"
	assertCUEString(t, val, "step2.result", "hello world")

	// step3 hashes the trimmed result
	expected := sha256.Sum256([]byte("hello world"))
	assertCUEString(t, val, "step3.result", fmt.Sprintf("%x", expected[:8]))
}

// TestAcceptanceMixedStaticAndDynamic verifies that static CUE fields survive
// processing unchanged alongside dynamic function calls.
func TestAcceptanceMixedStaticAndDynamic(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	src := `
import "op"

name: "Alice"
age: 30
active: true
scores: [95, 87, 92]

config: {
	debug: false
	level: 5
}

shout: op.#Upper & {
	args: ["whisper"]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	// Static fields unchanged
	assertCUEString(t, val, "name", "Alice")
	assertCUEInt(t, val, "age", 30)
	assertCUEBool(t, val, "active", true)
	assertCUEBool(t, val, "config.debug", false)
	assertCUEInt(t, val, "config.level", 5)

	// Dynamic result correct
	assertCUEString(t, val, "shout.result", "WHISPER")
}

// TestAcceptanceMultipleFunctionCallsSameFunction calls the same function 3+
// times with different arguments and verifies all resolve correctly.
func TestAcceptanceMultipleFunctionCallsSameFunction(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Upper", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	src := `
import "op"

a: op.#Upper & {
	args: ["first"]
}

b: op.#Upper & {
	args: ["second"]
}

c: op.#Upper & {
	args: ["third"]
}

d: op.#Upper & {
	args: ["fourth"]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEString(t, val, "a.result", "FIRST")
	assertCUEString(t, val, "b.result", "SECOND")
	assertCUEString(t, val, "c.result", "THIRD")
	assertCUEString(t, val, "d.result", "FOURTH")
}

// TestAcceptanceComplexReturnTypes tests functions returning map[string]any
// and []any, verifying the CUE struct/list results are accessible.
func TestAcceptanceComplexReturnTypes(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegisterFunc("#MakeMap", func(key string) (map[string]any, error) {
		return map[string]any{
			"key":   key,
			"count": 42,
		}, nil
	})

	reg.MustRegisterFunc("#MakeList", func(n int) ([]any, error) {
		result := make([]any, n)
		for i := 0; i < n; i++ {
			result[i] = fmt.Sprintf("item_%d", i)
		}
		return result, nil
	})

	src := `
import "op"

info: op.#MakeMap & {
	args: ["color"]
}

items: op.#MakeList & {
	args: [3]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEString(t, val, "info.result.key", "color")
	assertCUEInt(t, val, "info.result.count", 42)

	// Verify list elements
	listVal := val.LookupPath(cue.ParsePath("items.result"))
	if listVal.Err() != nil {
		t.Fatalf("looking up items.result: %v", listVal.Err())
	}
	iter, err := listVal.List()
	if err != nil {
		t.Fatalf("getting list iterator: %v", err)
	}
	var elems []string
	for iter.Next() {
		s, _ := iter.Value().String()
		elems = append(elems, s)
	}
	if len(elems) != 3 {
		t.Fatalf("expected 3 list elements, got %d", len(elems))
	}
	for i, want := range []string{"item_0", "item_1", "item_2"} {
		if elems[i] != want {
			t.Errorf("items.result[%d] = %q, want %q", i, elems[i], want)
		}
	}
}

// TestAcceptanceFunctionReturningNestedStruct tests a function returning a
// map with nested slices, verifying deep access in the CUE result.
func TestAcceptanceFunctionReturningNestedStruct(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegisterFunc("#Profile", func() (map[string]any, error) {
		return map[string]any{
			"name":   "Alice",
			"scores": []any{95, 87, 92},
		}, nil
	})

	src := `
import "op"

profile: op.#Profile & {
	args: []
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEString(t, val, "profile.result.name", "Alice")

	scoresVal := val.LookupPath(cue.ParsePath("profile.result.scores"))
	if scoresVal.Err() != nil {
		t.Fatalf("looking up profile.result.scores: %v", scoresVal.Err())
	}
	iter, err := scoresVal.List()
	if err != nil {
		t.Fatalf("getting list iterator: %v", err)
	}
	var scores []int64
	for iter.Next() {
		n, _ := iter.Value().Int64()
		scores = append(scores, n)
	}
	if len(scores) != 3 {
		t.Fatalf("expected 3 scores, got %d", len(scores))
	}
	wantScores := []int64{95, 87, 92}
	for i, want := range wantScores {
		if scores[i] != want {
			t.Errorf("scores[%d] = %d, want %d", i, scores[i], want)
		}
	}
}

// TestAcceptanceCustomPackageName tests end-to-end processing with a custom
// package name instead of the default "op".
func TestAcceptanceCustomPackageName(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(StringFunc("#Reverse", func(s string) (string, error) {
		runes := []rune(s)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}))

	proc := NewProcessorWithPackage(reg, "fn")

	src := `
import "fn"

reversed: fn.#Reverse & {
	args: ["abcdef"]
}
`
	ctx := context.Background()
	val, err := proc.ProcessSource(ctx, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEString(t, val, "reversed.result", "fedcba")
}

// TestAcceptanceContextCancellation registers a function via RegisterFunc that
// checks ctx.Done(), passes an already-cancelled context, and verifies error.
func TestAcceptanceContextCancellation(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegisterFunc("#SlowWork", func(ctx context.Context, input string) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
			return "done: " + input, nil
		}
	})

	src := `
import "op"

work: op.#SlowWork & {
	args: ["test"]
}
`
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := ProcessSource(ctx, reg, src)
	if err == nil {
		t.Fatal("expected error from cancelled context, got nil")
	}
	if !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "context canceled")
	}
}

// TestAcceptanceFunctionTimeout registers a function with a very short Timeout
// that sleeps longer, verifying context deadline exceeded error.
func TestAcceptanceFunctionTimeout(t *testing.T) {
	reg := NewRegistry()

	reg.MustRegister(Function{
		Name:       "#SlowOp",
		ParamTypes: []CUEType{TypeString},
		ResultType: TypeString,
		Timeout:    10 * time.Millisecond,
		Execute: func(ctx context.Context, args []any) (any, error) {
			select {
			case <-time.After(5 * time.Second):
				return "done", nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})

	src := `
import "op"

slow: op.#SlowOp & {
	args: ["input"]
}
`
	ctx := context.Background()
	_, err := ProcessSource(ctx, reg, src)
	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if !strings.Contains(err.Error(), "deadline exceeded") {
		t.Errorf("error = %q, want to contain %q", err.Error(), "deadline exceeded")
	}
}

// TestAcceptanceReflectRegistrationEndToEnd registers several functions via
// RegisterFunc (with and without context), processes CUE, and verifies results.
func TestAcceptanceReflectRegistrationEndToEnd(t *testing.T) {
	reg := NewRegistry()

	// Without context
	reg.MustRegisterFunc("#Length", func(s string) (int, error) {
		return len(s), nil
	})

	// With context
	reg.MustRegisterFunc("#Greet", func(ctx context.Context, name string) (string, error) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "Hello, " + name + "!", nil
	})

	// Variadic
	reg.MustRegisterFunc("#Join", func(parts ...string) (string, error) {
		return strings.Join(parts, " "), nil
	})

	// Numeric
	reg.MustRegisterFunc("#Multiply", func(a, b float64) (float64, error) {
		return a * b, nil
	})

	src := `
import "op"

length: op.#Length & {
	args: ["hello"]
}

greeting: op.#Greet & {
	args: ["Bob"]
}

joined: op.#Join & {
	args: ["one", "two", "three"]
}

product: op.#Multiply & {
	args: [6, 7]
}
`
	ctx := context.Background()
	val, err := ProcessSource(ctx, reg, src)
	if err != nil {
		t.Fatalf("ProcessSource failed: %v", err)
	}

	assertCUEInt(t, val, "length.result", 5)
	assertCUEString(t, val, "greeting.result", "Hello, Bob!")
	assertCUEString(t, val, "joined.result", "one two three")
	assertCUEFloat(t, val, "product.result", 42.0)
}

// --- helpers ---

func assertCUEString(t *testing.T, val cue.Value, path, want string) {
	t.Helper()
	v := val.LookupPath(cue.ParsePath(path))
	if v.Err() != nil {
		t.Fatalf("looking up %q: %v", path, v.Err())
	}
	got, err := v.String()
	if err != nil {
		t.Fatalf("getting string at %q: %v", path, err)
	}
	if got != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func assertCUEInt(t *testing.T, val cue.Value, path string, want int64) {
	t.Helper()
	v := val.LookupPath(cue.ParsePath(path))
	if v.Err() != nil {
		t.Fatalf("looking up %q: %v", path, v.Err())
	}
	got, err := v.Int64()
	if err != nil {
		t.Fatalf("getting int at %q: %v", path, err)
	}
	if got != want {
		t.Errorf("%s = %d, want %d", path, got, want)
	}
}

func assertCUEFloat(t *testing.T, val cue.Value, path string, want float64) {
	t.Helper()
	v := val.LookupPath(cue.ParsePath(path))
	if v.Err() != nil {
		t.Fatalf("looking up %q: %v", path, v.Err())
	}
	got, err := v.Float64()
	if err != nil {
		t.Fatalf("getting float at %q: %v", path, err)
	}
	if got != want {
		t.Errorf("%s = %f, want %f", path, got, want)
	}
}

func assertCUEBool(t *testing.T, val cue.Value, path string, want bool) {
	t.Helper()
	v := val.LookupPath(cue.ParsePath(path))
	if v.Err() != nil {
		t.Fatalf("looking up %q: %v", path, v.Err())
	}
	got, err := v.Bool()
	if err != nil {
		t.Fatalf("getting bool at %q: %v", path, err)
	}
	if got != want {
		t.Errorf("%s = %v, want %v", path, got, want)
	}
}
