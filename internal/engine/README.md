# First milestone evaluator

The evaluator implements the six queries in [first-milestone.ewe](../../lang-examples/first-milestone.ewe). It supports positive facts and rules, facts loaded from CUE data, recursive relations, immutable parameterized objects, protocol-directed goals, clause-local logical variables, CUE descriptions, `entails`, `refine`, `field`, `less`, and explanation graphs.

## Evaluation and identity

`Evaluate(context, program, query, options)` computes a demand-driven positive fixed point. It creates one answer table per relation per immutable object instance, discovers tables through rule bodies, and repeats rounds until no table or answer is added. Recursive calls consume existing table answers rather than recursively traversing Go call frames. This handles cycles and left recursion over the milestone's finite inventory.

Object identity includes the object template, dependency instances, and CUE parameter descriptions. Constructors are interned conservatively. Expressions and relation constraints are recompiled in each instance's actual CUE parameter scope, using the resolver's already-loaded import snapshot. Evaluation does not load files, fetch modules, call registered Go functions, or modify source facts.

An answer retains both CUE constraints and equality between whole logical variables. Shared unknowns are not reduced to independent fields. Table answers are deduplicated using public bidirectional raw subsumption, with identical exported CUE syntax as a conservative fallback when subsumption is inexact. No disjunction or integer domain is enumerated. Incomplete values can appear in a completed search.

Rule body goals run from left to right. An entailment test that lacks sufficient information fails that derivation; it is not suspended awaiting later body goals. Relation tables are computed from their own source facts and clauses, independently of a caller's argument filters. A caller's production constraint therefore cannot become evidence that an observed service was in production.

## Fact sources

A table reads its instance's `facts` members after the clause facts for its relation. Each source compiles once per instance through the loaded import snapshot and is read once, so a parameterized object selects its own data. Each element's fields unify with the table's argument domains, exactly as a literal fact's arguments do. A conflicting value is a `constraint_conflict` rejection of that fact. A wrong shape found during evaluation is an evaluator error anchored on the member: an unknown relation field, a non-list, a non-struct element, a missing or extra field, or a source that cannot be inspected. A loaded fact's proof has kind `fact`, and its span names the element in the CUE data file. Elements produced by a comprehension share the comprehension's position.

CUE exports a value derived inside a comprehension, once unified with another value, through references to the comprehension's unbound variables. Each loaded value is therefore rebuilt from its own exported syntax when it is read, with the same default-preserving export that `entails` uses.

## Constraint operations

`refine(input, requirement, output)` unifies the first two descriptions and binds a separate output. It does not rewrite the input description or its source fact. If the same logical variable is explicitly used for input and output, normal logical-variable equality applies. An incompatible refinement rejects that branch while successful alternatives remain available.

`field(record, path, out)` looks up a concrete CUE path, parsed with `cue.ParsePath`, on the record's current description and binds `out` to that sub-value by unification. A literal `out` is a compatibility filter: `field(?u, "status", "DEPROVISIONED")` accepts a status of `"ACTIVE" | "DEPROVISIONED"`. Use `entails` for evidence. Optional, pattern-only, and open-struct fields are absent, and so is a field of a disjunctive record; each rejects the branch as `field_absent`. A non-concrete, default-bearing, or unparseable path rejects as `field_path`. A default in the field value stays unselected.

`less(a, b)` holds when CUE's own `<` evaluates to `true`, so int and float comparison follows CUE. Both values must have a concrete kind, which excludes defaults and incomplete values; otherwise the branch rejects as `not_comparable`. Kinds that CUE cannot order, or that differ, such as `1` and `"a"`, also reject as `not_comparable`. A false comparison, including equal values, rejects as `not_less`.

`entails(description, requirement)` succeeds only when CUE's public subsumption establishes the requirement from existing information. The engine materializes exported syntax through the same import snapshot before testing lazy imported schemas. It does not select observational defaults. The `Final` subsumption profile is used only for a description already known to be closed and verified to contain no defaults; CUE can select nested defaults in that profile even with `Raw`. Default-bearing or uncertain descriptions use raw subsumption only, which is conservative. The engine may decline an implication that this public API cannot establish; a failed test does not assert a negative fact.

Default detection is bounded and conservative. Open lists' element constraints, field patterns, disjunctions, and complex recursive constraints can exceed what the initial implementation proves. Such cases retain constraints and budgets; this milestone does not promise a complete decision procedure for arbitrary CUE theories.

Known unification conflicts count as rejected branches. An incomplete constraint operation marks the overall search incomplete. Compilation, formatting, or evaluator faults return an error rather than a completed empty result.

## Explanations

Every answer has a proof ID. The result's graph contains supporting facts, rule applications, constraint operations, and source spans. Answer nodes share alternative derivations and can participate in cycles; paths through a recursive cycle are not expanded into infinitely many proof trees. Projection also preserves alternative supporting answers.

In-process answers retain authoritative `cue.Value` instances. `bindings` in JSON output contains full exported CUE syntax, which may include imports referring to the loaded module; `display` contains CUE's evaluated human-readable view. Neither uses JSON concretization or selects defaults. The exact syntax retains residual constraints such as optional fields that the compact display may omit. Whole-variable equalities are returned separately.

## Bounded execution

The defaults are 100,000 work units and 30 seconds per query. `with {work_limit: N, time_limit_ms: M, explain: true}` can override them. Work limits permit zero; time limits must be positive and representable as a Go duration.

Work accounts for expansion, matching, table and proof operations, CUE unification and validation, subsumption, expression compilation, normalization, default inspection, and rendering. Serialized or compiled text adds a unit per 256 bytes. This is an operation budget, not a measurement of CPU instructions inside CUE. Cancellation is checked at public API boundaries.

Public CUE operations are synchronous and cannot be interrupted inside an in-process call. `ewe run` therefore executes the loaded snapshot in a supervised child process. A hard deadline or cancellation kills and reaps the worker, including when a CUE operation is blocked. Already-streamed valid answers and their supporting graphs survive as an incomplete result; reported work after a kill is explicitly a lower bound. Later queries are not run after the snapshot worker is killed. A cooperative work-limit result can finish normally and allow subsequent queries to run on the same snapshot.

The grammar only permits whole logical variables; rules cannot wrap them in increasingly nested CUE expressions. `field` binds a sub-value of an existing binding, so recursion through it cannot grow values. Reading a fact source charges a unit per element, on top of compilation, normalization, and unification. The checker additionally rejects object constructors in recursive rule clauses. Protocol-directed recursion analysis overapproximates dispatch, so this restriction can reject some finite constructions. Tabling and these restrictions do not promise totality; budgets remain necessary.

## Run and test

```sh
go build -o /tmp/ewe ./cmd/ewe
/tmp/ewe check lang-examples/first-milestone.ewe
/tmp/ewe run lang-examples/first-milestone.ewe
/tmp/ewe run --json lang-examples/first-milestone.ewe
/tmp/ewe run --explain lang-examples/first-milestone.ewe
```

CLI exit statuses: `0` means every search completed (including empty results), `1` means a program or evaluator error, `2` means invalid command usage, and `3` means incomplete execution. The milestone intentionally returns `3` because its sixth query has `work_limit: 1`. `go run` also reports that child exit status.

`go test ./internal/engine ./cmd/ewe` verifies the six expected outcomes, the trace example's four outcomes, loaded facts against equivalent literal facts, `field` and `less`, recursion and alternative proofs, symbolic equality, defaults and field presence, snapshot and parameter isolation, branch conflicts, retained partial answers, faults, and hard worker interruption. Tests do not substitute a different evaluator or use CUE internal APIs.
