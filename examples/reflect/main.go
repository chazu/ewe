package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/pkg/cuefunc"
)

// repeat returns a string repeated n times. Demonstrates a function
// without context.Context in the signature.
func repeat(s string, n int) (string, error) {
	return strings.Repeat(s, n), nil
}

// greetCtx demonstrates a function that accepts context.Context as
// the first parameter. The context is automatically injected by cuefunc.
func greetCtx(ctx context.Context, name string) (string, error) {
	return fmt.Sprintf("Hello, %s!", name), nil
}

// joinAll demonstrates a variadic function. It joins all string
// arguments with a separator.
func joinAll(sep string, parts ...string) (string, error) {
	return strings.Join(parts, sep), nil
}

func main() {
	reg := cuefunc.NewRegistry()

	// Register using RegisterFunc -- cuefunc inspects the function signature
	// via reflection and maps Go types to CUE types automatically.
	reg.MustRegisterFunc("#Repeat", repeat)   // func(string, int) (string, error)
	reg.MustRegisterFunc("#Greet", greetCtx)  // func(context.Context, string) (string, error)
	reg.MustRegisterFunc("#JoinAll", joinAll) // func(string, ...string) (string, error)

	src := `
import "op"

repeated: op.#Repeat  & { args: ["ha", 3] }
greeting: op.#Greet   & { args: ["World"] }
joined:   op.#JoinAll & { args: ["-", "alpha", "beta", "gamma"] }
`

	ctx := context.Background()
	val, err := cuefunc.ProcessSource(ctx, reg, src)
	if err != nil {
		log.Fatalf("ProcessSource failed: %v", err)
	}

	// Print results.
	fields := []struct {
		path string
		desc string
	}{
		{"repeated.result", "Repeat(\"ha\", 3)"},
		{"greeting.result", "Greet(ctx, \"World\")"},
		{"joined.result", "JoinAll(\"-\", \"alpha\", \"beta\", \"gamma\")"},
	}
	for _, f := range fields {
		result, err := val.LookupPath(cue.ParsePath(f.path)).String()
		if err != nil {
			log.Fatalf("%s: %v", f.path, err)
		}
		fmt.Printf("%-20s => %q\n", f.desc, result)
	}
}
