# ewe: CUE Custom Function Execution Library

Historical plan for the original library. The implemented library and its tests now live in [`pkg/cuefunc`](pkg/cuefunc), imported as `github.com/chazu/ewe/pkg/cuefunc`. The paths and API sketches below record the original design; see [README.md](README.md) for current usage.

A standalone Go library that lets you define Go functions, reference them in CUE files, and execute the CUE with those functions resolved to concrete values.

## What pudl Does

pudl had a system (since extracted to a separate project called `mu`) that works like this:

### The Pattern

**CUE side** declares function calls as structured data:
```cue
import "op"

greeting: op.#Uppercase & {
    args: ["hello, world!"]
}
// After processing: greeting.result == "HELLO, WORLD!"
```

**Go side** has three layers:

1. **Function interface** (`op.CustomFunction`):
   ```go
   type CustomFunction interface {
       Execute(ctx context.Context, args []interface{}) (interface{}, error)
   }
   ```

2. **Registry** (`glojure.Registry`) - maps CUE names like `#Uppercase` to function implementations, with metadata (cacheable, timeout, source language).

3. **Processor** (`cue.CUEProcessor`) - the core engine that:
   - Parses a CUE file into an AST
   - Walks the AST looking for `op.#FuncName & { args: [...] }` patterns
   - Looks up the function in the registry
   - Calls `Execute()` with the extracted args
   - Replaces the function call node with `{ result: <value> }` in the AST
   - Rebuilds and validates the modified CUE

This is purely AST-level rewriting. No CUE internal APIs. No `@extern`. It uses only the public `cue`, `cue/ast`, `cue/parser`, `cue/format`, and `cue/token` packages.

### What Makes It Work

The trick is that CUE's unification handles the rest. After the processor replaces function calls with result structs, CUE's normal evaluation takes over. So `greeting.result` resolves, validation constraints check out, and downstream references that depend on function outputs just work.

### What Was Tightly Coupled to pudl

- Glojure runtime dependency (Clojure-on-Go)
- pudl-specific package structure (`internal/glojure`, `internal/cue`, `internal/executor`)
- The registry mixed Go and Glojure function sources
- Hard-coded `op` import name and `#Name` convention

## Plan for ewe

### Goals

1. Extract and generalize the CUE AST-walking function execution pattern
2. Pure Go, no Glojure dependency
3. No CUE internal packages - only public API (`cue`, `cue/ast`, `cue/parser`, `cue/format`, `cue/cuecontext`)
4. Not tightly bound to a CUE version - all APIs used are stable public surface
5. Clean library API that's easy to integrate

### Architecture

```
ewe/
  go.mod
  function.go        # Function type and helpers
  registry.go        # Function registry with lookup
  processor.go       # CUE AST walker + function executor
  convert.go         # Go value <-> CUE AST node conversion
  ewe.go             # Top-level convenience API
  ewe_test.go        # Integration tests
  convert_test.go
  processor_test.go
  registry_test.go
  examples/
    basic/main.go
    chaining/main.go
```

### Public API

```go
package ewe

import "context"

// Function is a Go function callable from CUE.
type Function struct {
    // Name is the CUE identifier (e.g. "#Uppercase").
    // Must start with # to match CUE definition convention.
    Name string

    // Execute runs the function with the given arguments.
    Execute func(ctx context.Context, args []any) (any, error)

    // Cacheable indicates results can be cached for identical args.
    Cacheable bool

    // Timeout is the max execution duration (0 = no timeout).
    Timeout time.Duration
}

// Registry holds named functions.
type Registry struct { ... }

func NewRegistry() *Registry
func (r *Registry) Register(f Function)
func (r *Registry) MustRegister(f Function)
func (r *Registry) Get(name string) (Function, bool)
func (r *Registry) List() []Function

// Processor evaluates CUE source, executing registered functions.
type Processor struct { ... }

func NewProcessor(r *Registry) *Processor

// ProcessSource takes CUE source, executes functions, returns the
// unified cue.Value with all function calls resolved.
func (p *Processor) ProcessSource(src string) (cue.Value, error)

// ProcessFile reads and processes a CUE file.
func (p *Processor) ProcessFile(filename string) (cue.Value, error)

// ProcessValue takes an already-parsed cue.Value, walks it for
// function call patterns, executes them, and returns the resolved value.
func (p *Processor) ProcessValue(v cue.Value) (cue.Value, error)

// --- Convenience constructors for common function shapes ---

// StringFunc creates a Function from a simple string->string Go func.
func StringFunc(name string, f func(string) (string, error)) Function

// StringsFunc creates a Function that takes variadic strings.
func StringsFunc(name string, f func(...string) (string, error)) Function

// MathFunc creates a Function from a numeric operation.
func MathFunc(name string, f func(a, b float64) (float64, error)) Function
```

### How It Works

The processor recognizes this CUE pattern:

```cue
fieldName: pkg.#FuncName & {
    args: [arg1, arg2, ...]
}
```

And transforms it to:

```cue
fieldName: {
    args: [arg1, arg2, ...]
    result: <computed value>
}
```

The package name (`pkg`) is configurable (defaults to `op`). The processor:

1. Parses CUE source into AST via `parser.ParseFile`
2. Walks `ast.Field` nodes looking for `ast.BinaryExpr` with `token.AND` op
3. Checks left side for `ast.SelectorExpr` matching `<pkg>.#<name>`
4. Extracts `args` from the right-side struct literal
5. Looks up and calls the registered function
6. Replaces the entire `BinaryExpr` with a struct containing `args` + `result`
7. Strips the synthetic `import "<pkg>"` declaration
8. Formats the modified AST back to source via `format.Node`
9. Compiles and validates with `cuecontext`

### Usage Example

```go
package main

import (
    "context"
    "fmt"
    "strings"

    "github.com/chazu/ewe"
)

func main() {
    reg := ewe.NewRegistry()

    reg.MustRegister(ewe.StringFunc("#Uppercase", func(s string) (string, error) {
        return strings.ToUpper(s), nil
    }))

    reg.MustRegister(ewe.StringsFunc("#Concat", func(parts ...string) (string, error) {
        return strings.Join(parts, ""), nil
    }))

    proc := ewe.NewProcessor(reg)

    val, err := proc.ProcessSource(`
        import "op"

        greeting: op.#Uppercase & {
            args: ["hello world"]
        }

        name: op.#Concat & {
            args: ["Jane", " ", "Doe"]
        }
    `)
    if err != nil {
        panic(err)
    }

    greeting := val.LookupPath(cue.ParsePath("greeting.result"))
    fmt.Println(greeting) // "HELLO WORLD"
}
```

### Implementation Phases

#### Phase 1: Core (MVP)
- [ ] `function.go` - `Function` type
- [ ] `registry.go` - Thread-safe registry with Register/Get/List
- [ ] `convert.go` - `ast.Expr` <-> Go value conversion (string, int, float, bool, null, lists)
- [ ] `processor.go` - AST walker, function call detection, execution, result injection
- [ ] `ewe.go` - `ProcessSource`, `ProcessFile` convenience functions
- [ ] `ewe_test.go` - End-to-end: register functions, process CUE, verify results

#### Phase 2: Robustness
- [ ] Multi-pass resolution (see section below)
- [ ] Nested struct results (maps, lists as return values)
- [ ] Error propagation with CUE source positions
- [ ] Configurable package name (not just `op`)
- [ ] Caching layer for cacheable functions

#### Phase 3: Ergonomics
- [ ] Typed convenience constructors (`StringFunc`, `MathFunc`, etc.)
- [ ] Reflection-based registration: `reg.RegisterFunc("#Add", myAddFunc)` that inspects the Go function signature
- [ ] CUE `op` package auto-generation (see section below)

### CUE Version Compatibility

All APIs used are from CUE's public surface:
- `cuelang.org/go/cue` - `Context`, `Value`
- `cuelang.org/go/cue/ast` - AST node types
- `cuelang.org/go/cue/cuecontext` - `New()`
- `cuelang.org/go/cue/format` - `Node()`
- `cuelang.org/go/cue/parser` - `ParseFile()`
- `cuelang.org/go/cue/token` - token constants

These have been stable across CUE versions. No `internal/` imports needed.

---

### Multi-Pass Resolution

#### The Problem

Function outputs can be used as inputs to other functions:

```cue
import "op"

greeting: op.#Uppercase & {
    args: ["hello, world!"]
}

// Uses greeting.result as input
whispered: op.#Lowercase & {
    args: [greeting.result]
}

// Chains further
message: op.#Concat & {
    args: ["Message: ", whispered.result]
}
```

In a single AST pass, when we encounter `whispered`, the arg `greeting.result` is still an `ast.SelectorExpr` pointing at an unresolved reference - we haven't computed `greeting` yet (or we have, but the AST node is a reference, not a literal). We can't just extract a string value from it.

#### Approach: Iterative Compilation

Rather than trying to resolve references at the AST level (which means reimplementing CUE's scoping/reference resolution), we use CUE's own evaluator as the resolver between passes.

```
Pass loop:
  1. Walk AST, find all function call sites
  2. For each call site, try to extract concrete args:
     - If all args are literals (string, int, etc.) -> execute, replace with result
     - If any arg is a reference (e.g. `greeting.result`) -> skip this call site
  3. Format the modified AST back to source
  4. Compile with cuecontext -> get a cue.Value
  5. Check: are there unresolved function calls remaining?
     - Yes -> extract the source back, re-parse, go to step 1
     - No  -> done, return the final cue.Value
```

After each pass, CUE evaluation resolves references. So after pass 1 resolves `greeting` to `{ args: [...], result: "HELLO, WORLD!" }`, the source now has `greeting` as a concrete struct. When we re-parse for pass 2, `greeting.result` is still an AST reference, but we can now compile the partial source with CUE and read back the concrete value of `greeting.result` to use as the arg for `whispered`.

#### Concrete Implementation

```go
func (p *Processor) processMultiPass(src string) (cue.Value, error) {
    const maxPasses = 16

    for pass := 0; pass < maxPasses; pass++ {
        file, err := parser.ParseFile("", src, parser.ParseComments)
        if err != nil {
            return cue.Value{}, err
        }

        // Find all function call sites in this AST
        calls := p.findCallSites(file)
        if len(calls) == 0 {
            break // no more function calls, we're done
        }

        // Try to compile what we have so far to resolve references
        ctx := cuecontext.New()
        partial := ctx.CompileString(src)
        // (partial may have errors if there are still unresolvable refs - that's ok)

        resolved := 0
        for _, call := range calls {
            args, err := p.extractArgs(call, partial)
            if err != nil {
                continue // args not yet concrete, skip
            }

            result, err := p.execute(call.funcName, args)
            if err != nil {
                return cue.Value{}, fmt.Errorf("pass %d: %s: %w", pass, call.funcName, err)
            }

            p.replaceCallWithResult(file, call, result)
            resolved++
        }

        if resolved == 0 {
            // Made no progress - either a cycle or permanently unresolvable args
            return cue.Value{}, fmt.Errorf("pass %d: no function calls could be resolved (%d remaining)", pass, len(calls))
        }

        // Format back to source for next pass
        src, err = formatNode(file)
        if err != nil {
            return cue.Value{}, err
        }
    }

    // Final compilation
    ctx := cuecontext.New()
    val := ctx.CompileString(src)
    if val.Err() != nil {
        return cue.Value{}, val.Err()
    }
    return val, nil
}
```

#### Arg Extraction Strategy

The key difference from single-pass: when extracting args, we check two sources:

1. **AST literals** - if the arg is `ast.BasicLit` (string, number) or `ast.Ident` (true/false/null), extract directly
2. **Compiled value lookup** - if the arg is a reference like `greeting.result`, use the partially-compiled `cue.Value` to look up the concrete value:
   ```go
   func (p *Processor) resolveRef(ref ast.Expr, compiled cue.Value) (any, error) {
       // Convert AST selector chain to a CUE path
       path := selectorToPath(ref) // e.g. "greeting.result"
       v := compiled.LookupPath(cue.ParsePath(path))
       if v.Err() != nil || v.IncompleteKind() != v.Kind() {
           return nil, fmt.Errorf("not yet concrete")
       }
       // Extract the Go value
       return valueToGo(v)
   }
   ```

#### Cycle Detection

If a pass resolves zero calls, it means either:
- All remaining calls have args that depend on each other circularly
- An arg references something that will never resolve

We detect this by checking `resolved == 0` after a pass. The error message reports which calls remain unresolved and what their pending arg references are.

#### Ordering Optimization (Optional)

For large files, we could build a dependency graph before executing:

1. Scan all call sites and their arg references
2. Build a DAG: `whispered` depends on `greeting`, `message` depends on `whispered`
3. Topologically sort
4. Execute in order in a single pass

This avoids repeated parsing/compilation. But the iterative approach is simpler, correct, and fast enough for typical use cases (most CUE files have < 100 function calls). We can add topo-sort as an optimization later if profiling shows it matters.

---

### Auto-Generation of the `op` CUE Package

#### The Problem

When a CUE file says `import "op"` and uses `op.#Uppercase`, CUE needs an actual package with those definitions for the file to compile. pudl hand-wrote these. This creates a sync problem: if you register a new function in Go, you must manually add the matching CUE definition.

#### What Needs Generating

For each registered function, we need a CUE definition that describes the call shape. For a function `#Uppercase` that takes a string and returns a string:

```cue
package op

#Uppercase: {
    args: [string]
    result: string
}
```

For `#Concat` that takes variadic strings:

```cue
#Concat: {
    args: [...string]
    result: string
}
```

For `#Add` that takes two ints:

```cue
#Add: {
    args: [int, int]
    result: int
}
```

The definitions serve two purposes:
1. **CUE compilation** - without them, `import "op"` fails
2. **Type checking** - CUE validates that args match the declared types before we even get to Go execution

#### Approach: Generate at Processor Init Time

The processor already knows about all registered functions and the configured package name. It can generate the CUE package source and make it available to the CUE compiler.

```go
// GeneratePackageSource produces CUE source for all registered functions.
func (r *Registry) GeneratePackageSource(pkgName string) string
```

Output for a registry with `#Uppercase`, `#Concat`, `#Add`:

```cue
// Code generated by ewe. DO NOT EDIT.
package op

#Uppercase: {
    args: [string]
    result: string
}

#Concat: {
    args: [...string]
    result: string
}

#Add: {
    args: [int, int]
    result: int
}
```

#### Type Metadata on Functions

To generate accurate CUE types, we need to know param/return types. The `Function` struct gets additional fields:

```go
type Function struct {
    Name      string
    Execute   func(ctx context.Context, args []any) (any, error)
    Cacheable bool
    Timeout   time.Duration

    // ParamTypes describes each parameter's CUE type for schema generation.
    // If nil, defaults to all `_` (top/any).
    // Use CUEType constants: TypeString, TypeInt, TypeFloat, TypeBool, TypeBytes.
    ParamTypes []CUEType

    // Variadic indicates the last param type repeats (generates [...T]).
    Variadic bool

    // ResultType is the CUE type of the return value.
    // If zero, defaults to `_`.
    ResultType CUEType
}

type CUEType int

const (
    TypeAny    CUEType = iota // _
    TypeString                // string
    TypeInt                   // int
    TypeFloat                 // float
    TypeNumber                // number
    TypeBool                  // bool
    TypeBytes                 // bytes
    TypeList                  // [...]
    TypeStruct                // {...}
)
```

The typed convenience constructors set these automatically:

```go
func StringFunc(name string, f func(string) (string, error)) Function {
    return Function{
        Name:       name,
        ParamTypes: []CUEType{TypeString},
        ResultType: TypeString,
        Execute:    func(ctx context.Context, args []any) (any, error) {
            return f(args[0].(string))
        },
    }
}
```

#### How the Processor Uses the Generated Package

Two options:

**Option A: Overlay file system**

CUE's `load.Config` supports an `Overlay` map that provides virtual files. The processor generates the `op` package source and injects it as an overlay:

```go
overlay := map[string]load.Source{
    "/virtual/op/op.cue": load.FromString(registry.GeneratePackageSource("op")),
}
config := &load.Config{
    Overlay: overlay,
    // ...
}
```

This is clean but requires using `load.Instances` instead of `ctx.CompileString`, which changes the compilation model.

**Option B: Source injection (simpler)**

Since the processor already does AST rewriting, it can take a simpler approach: strip the `import "op"` declaration (as pudl did) and let function calls be resolved purely by AST pattern matching. The generated package source is then only needed if the user wants standalone CUE validation (e.g. editor tooling, `cue vet`).

In this case, `GeneratePackageSource` is an export utility:

```go
// WritePackage writes the generated CUE package to disk so that
// editors and `cue vet` can validate CUE files independently.
func (r *Registry) WritePackage(dir string, pkgName string) error
```

**Recommendation: Option B for the processor, with Option A available for users who need `load.Instances`-based compilation.**

The processor doesn't need the CUE package to work - it strips the import and matches on AST patterns. But `WritePackage` lets users write the definitions to disk for IDE support. And for users doing more complex CUE loading (multi-file modules with cross-references), we provide a helper that sets up the overlay.

#### Generation from Reflection (Phase 3)

For `RegisterFunc`-style registration where users pass an arbitrary Go function, we can infer `ParamTypes`/`ResultType` via reflection:

```go
func (r *Registry) RegisterFunc(name string, fn any) error
```

Given `func(a, b int) (int, error)`, reflection tells us:
- 2 params, both `int` -> `ParamTypes: []CUEType{TypeInt, TypeInt}`
- Returns `int` + `error` -> `ResultType: TypeInt`

Mapping: `string` -> `TypeString`, `int/int64` -> `TypeInt`, `float64` -> `TypeFloat`, `bool` -> `TypeBool`, `[]byte` -> `TypeBytes`. Unknown types default to `TypeAny`.
