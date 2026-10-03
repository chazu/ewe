// ewe checks companion-language programs. Query evaluation is not implemented.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/chazu/ewe/internal/parser"
	"github.com/chazu/ewe/internal/resolve"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "check" {
		fmt.Fprintln(stderr, "usage: ewe check <file.ewe>")
		return 2
	}
	filename := args[1]
	source, err := os.ReadFile(filename)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	file, err := parser.Parse(filename, source)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	program, err := resolve.Resolve(file, nil)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "checked %s: %d protocols, %d objects, %d queries (queries not evaluated)\n", filename, len(program.Protocols), len(program.Objects), len(program.Queries))
	return 0
}
