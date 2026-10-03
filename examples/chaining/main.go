package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/pkg/cuefunc"
)

func main() {
	reg := cuefunc.NewRegistry()

	reg.MustRegister(cuefunc.StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	reg.MustRegister(cuefunc.StringFunc("#Reverse", func(s string) (string, error) {
		runes := []rune(s)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}))

	reg.MustRegister(cuefunc.StringsFunc("#Concat", func(parts ...string) (string, error) {
		return strings.Join(parts, ""), nil
	}))

	// CUE source with chained function calls.
	// step1 uppercases "hello" -> "HELLO"
	// step2 concatenates a prefix with step1's result -> "result: HELLO"
	// step3 reverses step2's result -> "OLLEH :tluser"
	//
	// The processor resolves these across multiple passes:
	//   Pass 1: step1 resolves (no dependencies)
	//   Pass 2: step2 resolves (depends on step1.result, now available)
	//   Pass 3: step3 resolves (depends on step2.result, now available)
	src := `
import "op"

step1: op.#Uppercase & { args: ["hello"] }
step2: op.#Concat & { args: ["result: ", step1.result] }
step3: op.#Reverse & { args: [step2.result] }
`

	ctx := context.Background()
	val, err := cuefunc.ProcessSource(ctx, reg, src)
	if err != nil {
		log.Fatalf("ProcessSource failed: %v", err)
	}

	// Print each step's result to show the chain.
	steps := []string{"step1", "step2", "step3"}
	for _, name := range steps {
		result, err := val.LookupPath(cue.ParsePath(name + ".result")).String()
		if err != nil {
			log.Fatalf("%s.result: %v", name, err)
		}
		fmt.Printf("%s.result = %q\n", name, result)
	}
}
