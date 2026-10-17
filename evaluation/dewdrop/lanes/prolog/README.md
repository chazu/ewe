# SWI-Prolog lane

From the repository root:

```sh
brew install swi-prolog
swipl --version
# Build the shared cuecheck helper using evaluation/dewdrop/shared instructions.
python3 evaluation/dewdrop/lanes/prolog/run.py INPUT.json
swipl -q -f none -s evaluation/dewdrop/lanes/prolog/tests.pl -g run_tests -t halt
```

The implementation uses SWI-Prolog's JSON dictionaries and tabled evaluation.
It requires Python 3 standard library for process/JSON transport. `CUECHECK` may
override the shared helper executable path. Missing tools, malformed snapshots,
non-finite numbers, helper failures, and exhausted execution time return nonzero;
they cannot produce a complete report. The launcher shares a 28-second execution
budget across helper calls and Prolog. Setup/compilation is separate.

## Native rules versus transport

`rules.pl` implements all Dewdrop obligations and all graph, candidate-role,
observation, and power-balance queries. Native tabled relations calculate anatomy
and typed dependency closure, including cyclic graphs. Counts use ordinary
Prolog aggregation; absence becomes a violation only under the snapshot's role
completeness declaration. Discrepancy deltas are the checks with `violated`
verdicts; unresolved obligations have `unknown` verdicts. Diagnostic witnesses
are explicit rule output, not an automatically reconstructed proof graph.

`run.py` loads strict finite JSON, invokes the shared public-CUE helper for each
incomplete candidate, and transports the enriched snapshot to `main.pl`.
Arbitrary CUE compatibility, entailment, and residual constraints are **Go/CUE
helper functionality**, not a Prolog implementation of CUE. No topology traversal,
anatomy policy, quantity check, numerical balance, or output-bound decision lives
in Python. Contract v1.1 output bounds add an independent operating-regime
obligation: an all-zero but balanced trace cannot satisfy an active phase's
positive lower output bound. Zero remains valid for a deliberately unpowered
phase. Missing samples remain unknown; absent optional bounds add no check.

`rules.pl` exports individual queries plus `checks/2`, `answers/2`,
`validate_snapshot/1`, and `report/3`. These are deliberately reusable by the
separately implemented Logtalk lane. The same predicates and SWI-Prolog solver
underlie both lanes; interface organization must earn its incremental cost.

## Scope and maintenance

A second component family supported by this contract adds types, schemas, and
reviewed immediate-role requirements to the snapshot, with no changes to rules.
A new semantic family policy requires a new explicit predicate and coordinated
contract/expected-results change. Physical component instances are facts, not
Prolog classes or objects.

The implementation analyzes immutable finite snapshots. It does not materialize
anatomy, run numerical physics, infer observational completeness, or expose any
observation beyond the prefiltered input. Numeric checks assume time-aligned
summaries and use host floating arithmetic for JSON decimals. Passing these
checks says nothing about unexercised simulation paths. The launcher runs a fresh
Prolog process per snapshot, so table storage and facts do not leak between runs.

`tests.pl` independently exercises cycles, typed edges, override precedence,
unknown-versus-absent results, and trace conservation. The shared coordinator
corpus is the authoritative comparison, including the CUE-helper cases.
