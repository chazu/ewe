package ewe

import (
	"context"

	"cuelang.org/go/cue"
)

func ProcessSource(ctx context.Context, reg *Registry, src string) (cue.Value, error) {
	return NewProcessor(reg).ProcessSource(ctx, src)
}

func ProcessFile(ctx context.Context, reg *Registry, filename string) (cue.Value, error) {
	return NewProcessor(reg).ProcessFile(ctx, filename)
}
