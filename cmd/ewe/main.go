// ewe checks and evaluates companion-language programs.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/chazu/ewe/internal/engine"
	"github.com/chazu/ewe/internal/parser"
	"github.com/chazu/ewe/internal/resolve"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--worker" {
		os.Exit(worker(os.Args[2], os.Stdout))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(runContext(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runContext(context.Background(), args, stdout, stderr)
}

func runContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "run" {
		return evaluateFile(ctx, args[1:], stdout, stderr)
	}
	if len(args) != 2 || args[0] != "check" {
		fmt.Fprintln(stderr, "usage: ewe check <file.ewe> | ewe run [--explain] [--json] <file.ewe>")
		return 2
	}
	filename := args[1]
	program, err := loadProgram(filename)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := engine.Validate(program); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "checked %s: %d protocols, %d objects, %d queries (queries not evaluated)\n", filename, len(program.Protocols), len(program.Objects), len(program.Queries))
	return 0
}

func loadProgram(filename string) (*resolve.Program, error) {
	source, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	file, err := parser.Parse(filename, source)
	if err != nil {
		return nil, err
	}
	return resolve.Resolve(file, nil)
}
