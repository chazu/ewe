# Logtalk lane on SWI-Prolog

This lane measures Logtalk's incremental organization over **the same Prolog
rules and backend**, as required by the evaluation plan. It is not an independent
solver implementation or independent corroboration of those rules.

From the repository root:

```sh
brew install swi-prolog logtalk
python3 evaluation/dewdrop/lanes/logtalk/setup.py
# Build the shared cuecheck helper per evaluation/dewdrop/shared instructions.
python3 evaluation/dewdrop/lanes/logtalk/run.py evaluation/dewdrop/fixtures/cases/real_catalog.json
python3 evaluation/dewdrop/lanes/logtalk/test.py
```

Verified with Logtalk 3.102.0 and SWI-Prolog 10.0.2. Setup uses the vendor's
`logtalk_user_setup`, with `LOGTALKUSER` forced to this lane's ignored
`.cache/user`. It never initializes or alters `~/logtalk`. Setup is separate from
evaluation timing. Missing tools or setup fail explicitly. Generated Logtalk
compilation output lives in ignored `.lgt_tmp`.

## What Logtalk contributes

`policies.lgt` defines an actual `check_policy` protocol, a reusable
`selected_checks` category, and four policy objects:

- `anatomy_policy`: role identity, quantity, acyclicity, and family requirements.
- `materialization_policy`: runtime support for nested schemas.
- `failure_policy`: declared/effective candidate roles and mapping coverage.
- `binding_policy`: power balance and optional v1.1 output bounds in supplied
  trace summaries. Output bounds independently require an active binding to
  produce the expected output; conservation alone accepts a dead all-zero trace.

`dewdrop_evaluator` composes policy objects by message dispatch. Custom policy
subsets return check collections only; the complete-report entry point always
uses the full registry. It compares the resulting set against the shared
solver's complete check set and fails if a newly introduced rule has no selected
policy, preventing silent incomplete reports.

`tests.lgt` contains eleven native Logtalk tests for protocol conformance, full
coverage, policy isolation, unknown trace results, idempotent composition,
incomplete-data handling, report identity, legitimate active output, an all-zero
active violation, legitimate dead zero output, and unknown empty output. These are simple fail-fast
Logtalk tests; they do not claim a demonstrated advantage from the larger
`lgtunit` property-testing library. The shared Prolog tests exercise the solver.

## Exactly what is reused

All domain predicates, tabled graph traversal, arithmetic, completeness-aware
absence decisions, diagnostics, observation filtering, and answer construction
come from `../prolog/rules.pl`. Logtalk objects select and compose those checks;
they do not reimplement them. This is specifically an interface-reuse experiment.

`run.py` imports `prepare_input` from the Prolog launcher for strict finite JSON
ingestion and shared CUE-helper calls. Compatibility, entailment, and residual
CUE expressions are produced by that public Go/CUE helper, not by Logtalk.
`CUECHECK` overrides the executable path. `main.pl` transports JSON only. The
28-second total execution budget includes helper calls, Logtalk startup, and
evaluation. Failures return nonzero, never a successful empty report.

## Second family and tradeoffs

The supplied `second_family` valve fixture runs with **zero code changes**,
using the same data-driven requirements and policy interfaces. Prolog already
has that property; it is not an incremental Logtalk win. New semantics need
explicit solver predicates and policy registration, plus the shared contract
and expected-results update. Physical components remain facts rather than
objects, avoiding one object per simulated part.

This small exercise shows working interchangeable policy interfaces and reuse,
but does **not yet establish a maintenance advantage over Prolog modules**.
It adds setup, a dependency, and interface code. The simple adapter enumerates
the shared check relation separately for each policy and once for the coverage
guard, adding work. Larger policies may warrant a single evidence enumeration,
but optimizing that is outside this small comparison.

All 17 frozen v1.1 fixtures matched the expected checks and answer sets in the
coordinator harness, including the all-zero converter mutant and residual
semantics checks.
The local runs took roughly a quarter second each on this machine, including
helper calls. Tiny fixtures are not evidence of comparative scalability.

Passing means consistency with the supplied finite snapshot and trace checks.
It does not run physics, establish physical causation, prove hidden data is
unavailable upstream, or validate unexercised runtime paths. Discrepancy deltas
are `violated` rows, with `unknown` rows kept separate. Diagnostic text is
explicit shared-rule evidence, not an automatically reconstructed proof graph.
