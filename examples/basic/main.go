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
	// Create a registry and register functions.
	reg := cuefunc.NewRegistry()

	reg.MustRegister(cuefunc.StringFunc("#Uppercase", func(s string) (string, error) {
		return strings.ToUpper(s), nil
	}))

	reg.MustRegister(cuefunc.MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))

	// CUE source that calls both functions.
	src := `
import "op"

greeting: op.#Uppercase & { args: ["hello world"] }
sum:      op.#Add & { args: [17, 25] }
`

	ctx := context.Background()
	val, err := cuefunc.ProcessSource(ctx, reg, src)
	if err != nil {
		log.Fatalf("ProcessSource failed: %v", err)
	}

	// Extract and print results.
	greetingResult, err := val.LookupPath(cue.ParsePath("greeting.result")).String()
	if err != nil {
		log.Fatalf("greeting.result: %v", err)
	}
	fmt.Printf("greeting.result = %q\n", greetingResult)

	sumResult, err := val.LookupPath(cue.ParsePath("sum.result")).Float64()
	if err != nil {
		log.Fatalf("sum.result: %v", err)
	}
	fmt.Printf("sum.result      = %v\n", sumResult)
}
