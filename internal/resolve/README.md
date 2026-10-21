# Name resolution and CUE modules

`Resolve(file, config)` resolves the AST from `internal/parser` into a `Program`. `config` is an optional public CUE `load.Config`; by default the loader starts in the Ewe source file's directory and discovers `cue.mod` normally. The input configuration and syntax tree are not mutated. With a default loader context, each resolution loads a fresh import snapshot. Host-supplied CUE loader contexts retain their own caching and concurrency rules.

The resolver loads every declared CUE import, including unused imports. It uses `cue/load.Instances`, a virtual source overlay, and the public `cue/build` and `cue.Context` APIs. Expression imports, standard CUE builtin packages, transitive package dependencies, and module language versions are handled by CUE. It never substitutes a different package when an import fails. Virtual bridge and expression files are not written to disk.

Each CUE expression is compiled as a root embedding, preserving its value semantics. A synthetic definition wrapper would close ordinary structs, so the adapter does not use one. Partial descriptions remain `cue.Value` instances: they are not converted to Go data, serialized through JSON, concretized, or assigned an observational default. The original expression and its source span remain available for later evaluation.

Global imports, protocols, and objects share a namespace. All object signatures are resolved before clauses and queries, allowing forward references and recursive goals. Duplicate declarations, unknown names, arity errors, and directed calls to private relations produce Ewe source diagnostics. An object's private helpers are accessible through local, unqualified goals. Protocols supply public relation declarations to implementing objects; they do not require a proof that a relation has any answers.

Initial protocol conformance is structural and conservative: the required public relations must exist with the same arity and equivalent CUE argument constraints. Equivalence uses public subsumption in both directions with `cue.Raw()`, preserving defaults and closedness. Overlapping constraints are insufficient. Objects may explicitly restate an equivalent protocol signature, or supply a matching public interface without an `implements` clause.

Object parameters resolve either to an Ewe protocol or to CUE constraints. Protocol arguments bind to object names, constructors, or protocol parameters from the caller. CUE arguments are unified with the complete CUE parameter scope, allowing constraints between parameters to see all supplied values. Logical variables cannot supply immutable constructor arguments. CUE-valued object parameters remain symbolic templates in object bodies; the query engine must later compile those descriptions in the actual instance's parameter scope.

Logical variables share identity within one clause or query and have separate identities in other clauses and queries. `entails`, `refine`, `field`, and `less` are recognized as builtins with arities two, three, three, and two; their logic is not evaluated. A literal `field` path that cannot be a string, or a concrete one that `cue.ParsePath` rejects, is an error. `facts` and the builtin names cannot name relations. Asserted facts are checked for compatibility with their relation's domain while their original descriptions are retained. Compatibility does not become observational evidence. Constraint conflicts during future search remain the query engine's responsibility.

A `facts` member compiles its CUE expression in the object's parameter scope. Its value must be a struct whose fields name relations of the object. Each field holds a list of structs whose regular fields are exactly the relation's parameter names; optional fields do not count. Each value must be compatible with its relation's constraints. Resolution checks this when the value can be inspected, and anchors errors on the member. A source that depends on a CUE-valued object parameter and is still incomplete is deferred, and evaluation repeats the checks per instance. `Program.Facts` performs the reading in both phases. It guards `List` and `Fields`, which would otherwise select a default, so a default-bearing source, list, or element is a shape error. A loaded fact's span is its element's position in the data file, or the member's span when the data is inline in the Ewe file.

Query options accept concrete `work_limit` (a nonnegative 64-bit integer), `time_limit_ms` (a positive duration in milliseconds), and `explain` (a boolean). Unknown fields, overflow, and invalid options are rejected. Resolution validates this configuration; [`internal/engine`](../engine) enforces it during execution.

`Program` retains resolved goals, receiver and constructor bindings, clause-scoped variables, and compiled CUE descriptions. All CUE values belong to one context. Treat a successfully resolved program as read-only. Compiler diagnostics map generated CUE expression positions back to the original Ewe file; underlying CUE errors retain schema-file locations through `Error.Unwrap`.

Check the milestone from the repository root:

```sh
go run ./cmd/ewe check lang-examples/first-milestone.ewe
```

This checks syntax, loads schemas, and resolves the program. It does not evaluate the six queries. Run `go test ./internal/resolve ./cmd/ewe` for module, conformance, source mapping, and checker acceptance tests.

The evaluator uses `Program.Compile` to instantiate descriptions in actual parameter scopes and `Program.BuildDescription` to materialize public exported CUE ASTs. Both use the already-loaded import graph rather than the filesystem, preserving the resolution snapshot throughout execution.
