package cuefunc

import (
	"context"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// Test 1: #Secretf placeholder/ref-count mismatch -> error.
func TestSecretfPlaceholderMismatch(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(Secretf("#Secretf"))
	proc := NewProcessor(reg)

	src := `
out: op.#Secretf & { args: ["Bearer {} {}", "ONLY_ONE"] }
`
	_, err := proc.ProcessSource(context.Background(), src)
	if err == nil {
		t.Fatal("expected placeholder/ref mismatch error, got nil")
	}
	if !strings.Contains(err.Error(), "placeholders") {
		t.Errorf("error = %q, want to mention placeholders", err.Error())
	}
}

// Test 2: #Secretf returns the template ref struct (pure, no I/O).
func TestSecretfReturnsRefStruct(t *testing.T) {
	reg := NewRegistry()
	reg.MustRegister(Secretf("#Secretf"))
	proc := NewProcessor(reg)

	src := `
out: op.#Secretf & { args: ["Bearer {}", "GITLAB_TOKEN"] }
`
	val, err := proc.ProcessSource(context.Background(), src)
	if err != nil {
		t.Fatalf("ProcessSource: %v", err)
	}
	tmpl, err := val.LookupPath(cue.ParsePath(`out.result."$secretTemplate"`)).String()
	if err != nil {
		t.Fatalf("lookup $secretTemplate: %v", err)
	}
	if tmpl != "Bearer {}" {
		t.Errorf("$secretTemplate = %q, want %q", tmpl, "Bearer {}")
	}
	ref, err := val.LookupPath(cue.ParsePath("out.result.refs[0]")).String()
	if err != nil {
		t.Fatalf("lookup refs[0]: %v", err)
	}
	if ref != "GITLAB_TOKEN" {
		t.Errorf("refs[0] = %q, want %q", ref, "GITLAB_TOKEN")
	}
}

// Test 3: goToCUEExpr on a revealed secret -> hard error (fail-closed guard).
func TestGoToCUEExprRefusesRevealedSecret(t *testing.T) {
	if _, err := goToCUEExpr(NewRevealedSecret("ghp_real_token")); err == nil {
		t.Fatal("expected hard error rendering a revealed secret, got nil")
	}
	rs := NewRevealedSecret("ghp_real_token")
	if _, err := goToCUEExpr(&rs); err == nil {
		t.Fatal("expected hard error rendering a *revealed secret, got nil")
	}
	// And the plaintext must not appear if an error string is built around it.
	_, err := goToCUEExpr(NewRevealedSecret("ghp_real_token"))
	if strings.Contains(err.Error(), "ghp_real_token") {
		t.Errorf("error leaked the secret value: %q", err.Error())
	}
}

// Test 4: keystone regression — a ref struct cannot be interpolated into a
// string. If this ever compiles cleanly, the whole taint property has regressed.
func TestKeystoneRefCannotInterpolate(t *testing.T) {
	cctx := cuecontext.New()
	v := cctx.CompileString(`
x: {"$secret": "TOKEN"}
s: "Bearer \(x)"
`)
	err := v.Validate(cue.Concrete(true))
	if v.Err() == nil && err == nil {
		t.Fatal("ref struct interpolated into a string compiled cleanly — taint property regressed")
	}
}
