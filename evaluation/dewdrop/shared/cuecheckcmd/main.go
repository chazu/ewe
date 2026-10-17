// cuecheck uses public CUE APIs only. It is shared host work, not lane credit.
package main

import (
	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	var in struct {
		Actual   string `json:"actual"`
		Required string `json:"required"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Actual) == "" || strings.TrimSpace(in.Required) == "" {
		return fmt.Errorf("actual and required must both be nonempty CUE expressions")
	}
	ctx := cuecontext.New()
	a := ctx.CompileString(in.Actual)
	r := ctx.CompileString(in.Required)
	if err := a.Validate(); err != nil {
		return fmt.Errorf("actual: %w", err)
	}
	if err := r.Validate(); err != nil {
		return fmt.Errorf("required: %w", err)
	}
	out := struct {
		Compatible  bool   `json:"compatible"`
		Established bool   `json:"established"`
		Residual    string `json:"residual"`
	}{}
	// Raw subsumption is deliberately conservative and never chooses defaults.
	out.Established = r.Subsume(a, cue.Raw()) == nil
	u := a.Unify(r)
	if u.Validate() == nil {
		out.Compatible = true
		b, err := format.Node(u.Syntax(cue.All(), cue.InlineImports(true)))
		if err != nil {
			return err
		}
		out.Residual = string(b)
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
