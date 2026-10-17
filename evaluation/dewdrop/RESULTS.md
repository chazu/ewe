# Dewdrop evaluation results: first bounded comparison

Date: 16 October 2026. Branch: `eval/dewdrop-four-systems`.

Follow-up: [matched authoring and source-fault trials](trials/RESULTS.md) now provide stronger runtime evidence and a corrected fresh-agent comparison. The results below remain the record of the first bounded exercise.

**All four implementations pass the same 17-case contract-v1.1 corpus. CUE is the strongest immediate authoring baseline; this exercise does not yet justify expanding Ewe or adopting Logtalk. Prolog is a credible next step if relational audits grow beyond the small host traversal already sufficient for CUE.** This is a judgment about the measured scope, not a general language ranking.

## Measured acceptance

| Implementation | Fixture runs | Check rows across corpus | Malformed-input probes | Median elapsed per fixture |
| --- | --- | --- | --- | --- |
| CUE 0.18.0-rc.1 | 17/17 pass | 2,216 match | 2/2 rejected | 0.091 s |
| Ewe, unchanged engine with CUE 0.16.1 | 17/17 pass | 2,216 match | 2/2 rejected | 0.388 s |
| SWI-Prolog 10.0.2 | 17/17 pass | 2,216 match | 2/2 rejected | 0.063 s |
| Logtalk 3.102.0 on the same SWI-Prolog | 17/17 pass | 2,216 match | 2/2 rejected | 0.249 s |

These are single acceptance runs on darwin/arm64, including process and helper startup but excluding setup/compilation. They are not controlled scalability benchmarks. Other validation work was occurring in the session. Do not interpret these timings as a production speed ranking.

Passing means matching expected satisfied, violated, and unknown outcomes. The real catalog fixture intentionally includes a violated runtime-nesting obligation. A successful evaluator does not imply every inspected component is conformant.

The runner checks complete check sets and answer sets, nonempty diagnostic details, exact boolean types, and semantic equivalence of residual CUE values in both directions. It rejects a narrowed concrete answer where a partial description should survive. Evidence: [acceptance.json](results/acceptance.json), [example reports](results/examples/), and the [frozen contract](CONTRACT.md).

## What worked

- All lanes distinguished a missing bearing in a complete schema from missing information in a partial snapshot.
- All handled recursive schema cycles without unbounded traversal and reported the policy violation.
- A profile override replaced rather than merged the default candidate roles.
- No lane invented a confirmed culprit before inspection. After inspection, each returned the actual resolver-selected bearing. The adapter's access-control boundary itself was not tested.
- Shared-dependency queries found `main_power_bus` and `main_battery` for the two pump paths, and removed those findings after controlled independent-power rewiring. Adjacency did not count as a power/drive dependency.
- Every lane preserved the incomplete pressure constraint and distinguished compatibility from established evidence, including the default-bearing candidate.
- A second valve family worked without changes to any lane's general rules. Logtalk inherits this property from the same generic Prolog predicates; it is not an incremental Logtalk win.
- Real converter binding/solver measurements passed settled energy balances and independent output-range requirements across seven operating points.

## Independent review changed the experiment

The first contract checked power conservation alone. Review reproduced that replacing every measurement with zero still passed all conservation checks: a dead binding can conserve zero energy. Contract v1.1 adds operating-output bounds and an `allzero_converter` mutant. All four lanes now reject the active phases of that mutant while accepting legitimate unpowered output. This demonstrates why independently reviewed behavior contracts matter more than the choice of checker language.

Review also reproduced three false-pass risks in the harness/helper: an unknown fixture selector could run zero normal cases and pass; Python could equate integer 0/1 with boolean verdicts; and a missing CUE helper expression could compile as an unconstrained input. These were fixed and covered by six harness regression tests. Trace mutations now carry a synthetic label at the trace level, not only at the containing case. The exporter also refuses to infer universal nested support from a single child and preserves explicit quantity presence.

## CUE 0.18 findings

The CUE lane actually ran the RC with language version 0.18 and `@experiment(functions)`. Native functions computed completeness-aware verdicts and numeric residuals. CUE implemented the concrete validation, joins, counts, and structured discrepancy reports. It still used a small Python closure algorithm for recursion, and the common Go/CUE 0.16.1 helper for partial-value comparison. Those costs are explicitly attributed to the host.

The downloaded public RC module did not contain `ee/cue/gofunc`. No supported Go-function bridge was assumed or exercised. This is not a claim that a separately packaged bridge cannot exist; its availability and terms remain outside the demonstrated setup.

Ewe's isolated upgrade had two distinct outcomes:

1. Merely changing the dependency to 0.18 RC failed to compile because `ast.File.LanguageVersion` was removed.
2. Replacing the two accesses with the public `File.Pos().LanguageVersion()` API restored compilation. Engine, parser, resolver, and CLI tests passed, and the adapted binary passed the shared corpus.

The migration does **not** integrate native functions end-to-end. An imported native function can produce `10` in a fact, but testing that value with Ewe entailment fails when exported syntax is reparsed without its functions experiment. A direct native function literal in an Ewe CUE expression also fails. Exact patch, probes, commands, and errors are retained in the [Ewe lane](lanes/ewe/README.md). Production Ewe and its dependency remain unchanged.

## Development and maintenance observations

Four different subagents wrote the four lanes. This is not a controlled LLM-productivity study: prompts, integration obligations, shared code, and debugging histories were not identical, so no first-pass or token-efficiency ranking is claimed.

| Option | Observed simplification | Observed cost |
| --- | --- | --- |
| CUE | Concise authoring/shape contracts and explicit discrepancy records; native RC functions are useful | Generic recursive closure and partial comparison remain host code |
| Ewe | Native recursive queries and CUE-valued alternatives, plus inspectable derivation support | Counts/absence reports still need host code; a new language/runtime and CUE-upgrade seams remain |
| Prolog | All finite relational checks, closure, arithmetic, and absence handling fit one rule module | Additional runtime, translation, explicit provenance conventions, and shared CUE helper |
| Logtalk | Working reusable policy interfaces and coverage-safe composition | Reuses the Prolog reasoning; extra setup and interface code with no demonstrated maintenance reduction yet |

Structured discrepancy deltas were useful in every implementation. They do not require a new Ewe primitive: positive relations plus explicit complete-set comparison worked. Ewe's stronger case is the combined constraint/derivation experience, which this small corpus shows functioning but does not yet show users needing enough to justify expansion.

## Verification and practical limits

Executed successfully:

- The four-lane acceptance suite: 68 normal runs and eight malformed-input probes.
- Six regression tests protecting the coordinator against false passes.
- Twelve native Prolog tests and eleven native Logtalk policy tests.
- Ewe root `go test ./...`.
- Focused Tartan converter and durable-failure tests, plus `TestTrajectoryGoldens` in the real test runner. These are separate evidence that existing production tests pass; their assertions were not independently reimplemented in every language.
- A second exporter run reproducing the frozen source capture as JSON values.
- Isolated Ewe 0.18 migration tests and the retained successful/failing native-function probes.

The converter experiment uses production binding constructors and the production electrical solver in a small fixture. Only settled samples are compared. Direct failed/disabled/status-restored fixture transitions do not validate production repair dispatch, persistence, or transient response. The synthetic ten-watt and all-zero measurement mutants challenge checkers; they are not compiled mutations of Go source.

The following parts of the larger plan remain open and must not be inferred from this result:

- Full-ship dt/dt/2 numerical comparison, long-duration transients, and coupled thermal/fluid conservation under perturbation.
- A source-level mutation campaign proving the affected runtime paths were exercised, including disconnected ratings and double-applied heat.
- Manufacturer/quality statistical effects across controlled populations and seeds.
- Full runtime recursive decomposition and inspection/repair-history guarantees.
- End-to-end player-visibility enforcement and hidden-state-leak attempts against the actual facade.
- A controlled repeated LLM-authoring task with independently scored repair effort.
- Large-catalog scaling, memory measurements, and cross-platform reproducibility.

## Decision supported now

Keep the current Ewe milestone stable. Use CUE contracts and discrepancy reports as the immediate baseline for Dewdrop authoring. Keep the Prolog implementation as the relational challenger; add Logtalk only if a larger policy collection makes its interfaces materially useful. Do not adopt all four in production.

The next discriminating experiment is a real new binding plus source-level mutations and coupled time-step runs. Choose a reviewed physical contract first, then measure whether CUE with small Go helpers becomes awkward enough for Prolog or Ewe to reduce total work. That experiment can change this recommendation; this bounded result does not justify a wholesale migration of Dewdrop.
