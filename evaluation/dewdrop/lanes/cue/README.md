# CUE 0.18 RC lane

This lane executes **CUE v0.18.0-rc.1**, with module language `v0.18.0` and
`@experiment(functions)`. It does not upgrade Ewe's Go dependency or replace the
globally installed CUE. The exact CLI version is checked on every run.

## Setup and run

From the repository root:

```sh
GOBIN=/tmp/dewdrop-cue-018-bin GOCACHE=/tmp/dewdrop-cue-018-gocache \
  go install cuelang.org/go/cmd/cue@v0.18.0-rc.1
# Build the shared helper using the evaluation's top-level setup instructions.
python3 evaluation/dewdrop/lanes/cue/run.py evaluation/dewdrop/fixtures/CASE.json
```

`DEWDROP_CUE` overrides the CLI pathname; `DEWDROP_CUECHECK` overrides the shared
helper pathname. The default helper is `evaluation/dewdrop/shared/cuecheck`.
Tools are installed outside this lane, so no cache files need committing.

## What CUE actually does

`rules.cue` validates the entire concrete snapshot shape before reasoning. Its
comprehensions perform joins, effective failure-profile selection, role counts,
uniqueness/reference checks, candidate/observation projection, dependency
intersection, and all structured obligation verdicts. The native `#Verdict`
function implements completeness-qualified verdicts. Native `#Residual` computes
power balance, using CUE arithmetic rather than Python float subtraction.
Contract v1.1's optional `output_bounds` is validated and evaluated natively in
CUE as an inclusive output-watt interval, independently of conservation. Reversed
or non-finite bounds are rejected; an empty sample list remains unknown.

The report represents discrepancy deltas as `violated` checks and keeps `unknown`
separate. Diagnostics include actual counts, effective roles, or violating sample
times. These are explicit witness summaries, not derivation proof graphs. No
native error-message parsing is required for semantic findings; malformed input
causes a nonzero exit.

## Host work and limitations

The Python launcher provides transport, two CUE exports, version/error handling,
set normalization, calls to the shared public-CUE expression helper, and one
generic directed-graph closure function. That closure is **host reasoning**, not
a native recursive CUE relation. CUE selects the typed edges and applies the
resulting reachability relation to domain obligations. The closure function is
16 physical lines including its signature and docstring; count the full launcher
separately when comparing total integration costs.

The helper provides compatibility, entailment and residual CUE text for each
candidate; its CUE version is the shared helper's version, **not automatically
0.18 RC**. This distinction is intentional: all lanes can share the same
incomplete-value semantics. Current native functions are tested by executing the
actual report, rather than credited only from release notes.

Each subprocess has a 20-second timeout; the common harness enforces the overall
30-second fixture budget. The algorithm terminates on finite cyclic graphs but
does not promise large-catalog scalability. Input NaN/Infinity is rejected;
output JSON cannot encode non-finite numbers. Conservation conclusions apply
only to the supplied, time-aligned samples and tolerance. No bindings execute
inside CUE, and observations are assumed already visibility-filtered.

Adding a second component family needs new snapshot rows and reviewed requirement
rows, with no changes to these rules, provided its policies fit contract v1.
Different numerical laws or anatomy policies require new CUE checks and an
explicit contract change; arbitrary physical correctness is not inferred.

## RC and Go bridge evidence

The locally downloaded `cuelang.org/go@v0.18.0-rc.1` module contains native-function
tests, including `cue/testdata/functions/native.txtar`, and its source demonstrates
structural-cycle rejection for recursive native functions. This implementation
therefore uses explicit host closure rather than claiming native tabled search.

The RC's public source module contains no `ee/cue/gofunc` package. The
[RC release notes](https://github.com/cue-lang/cue/releases/tag/v0.18.0-rc.1)
are not evidence of a publicly importable, supported function bridge in this
module. We did **not** exercise or rely on that bridge, and its separate packaging,
availability and terms remain unverified. The shared Go embedding helper is an
explicit public-API boundary, not the forthcoming Go-function bridge.

Initial development verification exercised valid data, duplicate roles, missing
role references, cyclic anatomy, unsupported nested materialization, and failed
power balance. Corpus-wide results belong in the coordinator's measured report.

The 16 frozen contract-v1 fixtures subsequently passed comparison against the
independent expected checks and answer sets, ignoring diagnostic wording and
residual text formatting. An independent RC CLI probe also checked residual
semantics: the partial pressure candidate rejects 199999 and accepts 200000 and
250000 while remaining non-concrete; the known candidate accepts only 250000;
the defaulted mode refinement rejects `dev` and accepts `production`; the
conflicting candidate has no residual. These probes do not establish general
equivalence between all CUE 0.16.1 and 0.18 RC semantics.
