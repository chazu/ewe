# ewe

Ewe is developing a companion language for relational reasoning over CUE types and values. Its existing CUE custom function execution library for Go lives in [`pkg/cuefunc`](pkg/cuefunc).

## Overview

`cuefunc` lets you define Go functions, reference them in CUE files, and execute the CUE with those functions resolved to concrete values. Function calls in CUE are declared as structured data (`op.#Func & { args: [...] }`), and `cuefunc` rewrites them to `{ args: [...], result: <value> }` via pure AST rewriting. No CUE internal APIs are used -- only the stable public surface (`cue/ast`, `cue/parser`, `cue/format`, `cue/cuecontext`).

The library is public so other Go projects can embed it. Existing callers should change their import from `github.com/chazu/ewe` to `github.com/chazu/ewe/pkg/cuefunc` and use the `cuefunc` package name; exported API names and execution behavior are preserved.

The first language milestone is implemented in [`lang-examples/first-milestone.ewe`](lang-examples/first-milestone.ewe): recursive queries over CUE descriptions, separate evidence and proposal queries, partial answers, explanations, and bounded execution.

The initial language parser is implemented in [`internal/parser`](internal/parser), with an AST in [`internal/syntax`](internal/syntax). It parses the milestone example and delegates CUE values and constraints to CUE's public parser APIs. Parsing does not load modules or evaluate queries.

[`internal/resolve`](internal/resolve) loads ordinary CUE modules, resolves objects and goals, checks protocol interfaces, and retains incomplete CUE descriptions. Check the milestone with:

```sh
go run ./cmd/ewe check lang-examples/first-milestone.ewe
```

The checker validates the program without evaluating its queries. Both parsing and resolution use only public CUE APIs.

Run the queries with the evaluator in [`internal/engine`](internal/engine):

```sh
go build -o /tmp/ewe ./cmd/ewe
/tmp/ewe run lang-examples/first-milestone.ewe
```

Use `run --explain` for supporting graphs or `run --json` for structured results with CUE syntax preserved. The first five milestone queries complete; the sixth intentionally reports an incomplete search because its work limit is one. An incomplete run exits with status `3`. Evaluation uses only public CUE APIs and runs in a supervised process for hard deadlines and cancellation.

[`lang-examples/trace`](lang-examples/trace) judges recorded runs of a digital twin. Its CUE package holds raw request/response records and projects each run into facts. The program loads a run with a `facts` member, extracts a recorded user's `id` with `field`, and orders steps with `less`:

```sh
/tmp/ewe run lang-examples/trace/deleted-users-stay-gone.ewe
```

## Install

```
go get github.com/chazu/ewe/pkg/cuefunc
```

## Quick Start

```go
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

	reg.MustRegister(cuefunc.MathFunc("#Add", func(a, b float64) (float64, error) {
		return a + b, nil
	}))

	src := `
import "op"

greeting: op.#Uppercase & { args: ["hello world"] }
sum:      op.#Add & { args: [17, 25] }
`

	ctx := context.Background()
	val, err := cuefunc.ProcessSource(ctx, reg, src)
	if err != nil {
		log.Fatal(err)
	}

	result, _ := val.LookupPath(cue.ParsePath("greeting.result")).String()
	fmt.Println(result) // "HELLO WORLD"

	sum, _ := val.LookupPath(cue.ParsePath("sum.result")).Float64()
	fmt.Println(sum) // 42
}
```

## API

### Function Types

Typed constructors for common function shapes:

```go
// string -> string
cuefunc.StringFunc("#Upper", func(s string) (string, error) { ... })

// ...string -> string
cuefunc.StringsFunc("#Concat", func(parts ...string) (string, error) { ... })

// (float64, float64) -> float64
cuefunc.MathFunc("#Add", func(a, b float64) (float64, error) { ... })
```

For full control, build a `Function` struct directly with a custom `Execute` func.

### Registry

```go
reg := cuefunc.NewRegistry()
reg.Register(f)          // returns error if name empty or duplicate
reg.MustRegister(f)      // panics on error
fn, ok := reg.Get(name)  // lookup by name
fns := reg.List()        // all functions, sorted by name
```

The registry is safe for concurrent use.

### Processor

```go
proc := cuefunc.NewProcessor(reg)
val, err := proc.ProcessSource(ctx, src)   // process CUE source string
val, err := proc.ProcessFile(ctx, path)    // read and process a CUE file
```

### Reflection Registration

Register arbitrary Go functions without manual type wiring. `cuefunc` inspects the signature via reflection and maps Go types to CUE types automatically.

```go
// Without context -- plain function signature
func repeat(s string, n int) (string, error) {
	return strings.Repeat(s, n), nil
}
reg.MustRegisterFunc("#Repeat", repeat)

// With context -- context.Context as first param is auto-injected
func greet(ctx context.Context, name string) (string, error) {
	return fmt.Sprintf("Hello, %s!", name), nil
}
reg.MustRegisterFunc("#Greet", greet)

// Variadic functions are supported
func joinAll(sep string, parts ...string) (string, error) {
	return strings.Join(parts, sep), nil
}
reg.MustRegisterFunc("#JoinAll", joinAll)
```

Functions must return `(result, error)`. Parameter types `string`, `int*`, `float*`, `bool` are mapped to corresponding CUE types; unknown types map to `_` (any).

### Convenience Functions

Top-level wrappers that create a processor internally:

```go
val, err := cuefunc.ProcessSource(ctx, reg, src)
val, err := cuefunc.ProcessFile(ctx, reg, filename)
```

## How It Works

The processor recognizes this CUE pattern:

```cue
import "op"

fieldName: op.#FuncName & {
    args: [arg1, arg2]
}
```

And transforms it to:

```cue
fieldName: {
    args: [arg1, arg2]
    result: <computed value>
}
```

Steps:

1. Parse CUE source into AST
2. Walk fields looking for `BinaryExpr` with `&` where the left side matches `<pkg>.#<Name>`
3. Extract `args` from the right-side struct literal
4. Look up and call the registered function
5. Replace the `BinaryExpr` with a struct containing `args` + `result`
6. Strip the synthetic `import "op"` declaration
7. Format the modified AST back to source
8. Compile and validate with `cuecontext`

## Multi-Pass Resolution

When function outputs feed into other function inputs, ewe resolves them across multiple passes:

```cue
import "op"

step1: op.#Uppercase & { args: ["hello"] }
step2: op.#Concat & { args: ["result: ", step1.result] }
step3: op.#Reverse & { args: [step2.result] }
```

- **Pass 1**: `step1` resolves (args are literals).
- **Pass 2**: `step2` resolves (`step1.result` is now concrete).
- **Pass 3**: `step3` resolves (`step2.result` is now concrete).

Between passes, the processor compiles the partial source with CUE to resolve references, then re-parses and continues. If a pass makes no progress (circular dependency or permanently unresolvable args), it returns an error. Maximum 16 passes.

## Custom Package Name

By default the processor matches `op.#FuncName`. Use `NewProcessorWithPackage` to change the package name:

```go
proc := cuefunc.NewProcessorWithPackage(reg, "funcs")
```

Then in CUE:

```cue
import "funcs"

greeting: funcs.#Uppercase & { args: ["hello"] }
```

## Examples

See the [`examples/`](examples/) directory:

- **basic** -- Register functions, process CUE source, read results.
- **chaining** -- Multi-pass resolution with chained function calls.
- **reflect** -- Reflection-based registration with and without `context.Context`.
