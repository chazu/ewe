// Package cuefunc evaluates CUE documents that call Go functions, replacing
// function call sites with their results through iterative AST rewriting.
package cuefunc

import (
	"context"

	"cuelang.org/go/cue"
)

// ProcessSource compiles and evaluates a CUE source string, executing any
// registered function calls found in it.
func ProcessSource(ctx context.Context, reg *Registry, src string) (cue.Value, error) {
	return NewProcessor(reg).ProcessSource(ctx, src)
}

// ProcessFile reads a CUE file from disk and evaluates it, executing any
// registered function calls found in it.
func ProcessFile(ctx context.Context, reg *Registry, filename string) (cue.Value, error) {
	return NewProcessor(reg).ProcessFile(ctx, filename)
}
