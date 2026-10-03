package cuefunc

import (
	"context"
	"strings"
	"testing"

	"cuelang.org/go/cue"
)

func upper(s string) (string, error) { return strings.ToUpper(s), nil }

// identityReg returns a registry with #Identity (echoes args[0]) and #Collect
// (echoes a list arg) — enough to exercise the resolution engine without I/O.
func identityReg() *Registry {
	reg := NewRegistry()
	reg.MustRegister(Function{
		Name: "#Identity",
		Execute: func(_ context.Context, args []any) (any, error) {
			return args[0], nil
		},
	})
	reg.MustRegister(Function{
		Name: "#Collect",
		Execute: func(_ context.Context, args []any) (any, error) {
			return args[0], nil
		},
	})
	return reg
}

// Test 1: nested .result reference inside a struct arg.
func TestResolveNestedRefInStruct(t *testing.T) {
	reg := identityReg()
	reg.MustRegister(StringFunc("#Up", upper))
	proc := NewProcessor(reg)

	src := `
_tok: op.#Up & { args: ["secret"] }
out:  op.#Identity & { args: [{header: {"PRIVATE-TOKEN": _tok.result}}] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, err := val.LookupPath(cue.ParsePath(`out.result.header."PRIVATE-TOKEN"`)).String()
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if got != "SECRET" {
		t.Errorf("header = %q, want %q", got, "SECRET")
	}
}

// Test 2: interpolated string arg referencing .result.
func TestResolveInterpolatedString(t *testing.T) {
	reg := identityReg()
	reg.MustRegister(StringFunc("#Up", upper))
	proc := NewProcessor(reg)

	src := `
_base: op.#Up & { args: ["dir"] }
out:   op.#Identity & { args: ["\(_base.result)/repos.json"] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, _ := val.LookupPath(cue.ParsePath("out.result")).String()
	if got != "DIR/repos.json" {
		t.Errorf("out.result = %q, want %q", got, "DIR/repos.json")
	}
}

// Test 3: builtin call arg (json.Marshal) with encoding/json import.
func TestResolveBuiltinCallArg(t *testing.T) {
	reg := identityReg()
	proc := NewProcessor(reg)

	src := `
import "encoding/json"
_data: op.#Identity & { args: [{a: 1, b: "x"}] }
out:   op.#Identity & { args: [json.Marshal(_data.result)] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, err := val.LookupPath(cue.ParsePath("out.result")).String()
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if !strings.Contains(got, `"a":1`) || !strings.Contains(got, `"b":"x"`) {
		t.Errorf("out.result = %q, want marshaled JSON of {a:1,b:x}", got)
	}
}

// Test 4: hidden-field call + hidden-field reference.
func TestResolveHiddenFields(t *testing.T) {
	reg := identityReg()
	reg.MustRegister(StringFunc("#Up", upper))
	proc := NewProcessor(reg)

	src := `
_a: op.#Up & { args: ["x"] }
_b: op.#Up & { args: [_a.result] }
out: op.#Identity & { args: [_b.result] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, _ := val.LookupPath(cue.ParsePath("out.result")).String()
	if got != "X" {
		t.Errorf("out.result = %q, want %q", got, "X")
	}
}

// Test 5: named comprehension build -> batch -> indexed join (example-5 core).
func TestResolveComprehensionBatchJoin(t *testing.T) {
	reg := identityReg()
	proc := NewProcessor(reg)

	src := `
_repos: op.#Identity & { args: [[{id: 1}, {id: 2}]] }
_reqs:  [ for r in _repos.result { path: "/p/\(r.id)" } ]
_batch: op.#Collect & { args: [_reqs] }
out:    op.#Identity & { args: [_batch.result[0].path] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, err := val.LookupPath(cue.ParsePath("out.result")).String()
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if got != "/p/1" {
		t.Errorf("out.result = %q, want %q", got, "/p/1")
	}
}

// Test 6: function call inside a comprehension body -> friendly error.
func TestResolveRejectsEffectInComprehension(t *testing.T) {
	reg := identityReg()
	proc := NewProcessor(reg)

	src := `
list: [ for i in [1, 2] { v: op.#Identity & { args: [i] } } ]
`
	_, err := proc.ProcessSource(context.Background(), src)
	if err == nil {
		t.Fatal("expected error for effect inside comprehension, got nil")
	}
	if !strings.Contains(err.Error(), "comprehension is not supported") {
		t.Errorf("error = %q, want comprehension-not-supported", err.Error())
	}
}

// Test 8: package-clause file — hidden labels resolve under the declared package.
func TestResolveHiddenUnderPackage(t *testing.T) {
	reg := identityReg()
	reg.MustRegister(StringFunc("#Up", upper))
	proc := NewProcessor(reg)

	src := `
package mymod

_a: op.#Up & { args: ["x"] }
out: op.#Identity & { args: [_a.result] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	got, _ := val.LookupPath(cue.ParsePath("out.result")).String()
	if got != "X" {
		t.Errorf("out.result = %q, want %q", got, "X")
	}
}

// Test 9: quoted struct label decodes to a Go map key without quotes (Change 4a).
func TestResolveQuotedLabelDecodes(t *testing.T) {
	reg := NewRegistry()
	var gotKeys []string
	reg.MustRegister(Function{
		Name: "#Capture",
		Execute: func(_ context.Context, args []any) (any, error) {
			m := args[0].(map[string]any)
			for k := range m {
				gotKeys = append(gotKeys, k)
			}
			return args[0], nil
		},
	})
	proc := NewProcessor(reg)

	src := `
out: op.#Capture & { args: [{"PRIVATE-TOKEN": "x"}] }
`
	if _, err := proc.ProcessSource(context.Background(), src); err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	if len(gotKeys) != 1 || gotKeys[0] != "PRIVATE-TOKEN" {
		t.Errorf("decoded keys = %v, want [PRIVATE-TOKEN] (no quotes)", gotKeys)
	}
}
