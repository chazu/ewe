# Ewe lane

This implementation executes the repository's existing Ewe engine, using its
unchanged CUE **v0.16.1** dependency. It does not claim CUE 0.18 capabilities.
`rules.ewe` is a reusable positive relational program. `run.py` inserts the input
snapshot as facts, runs all eleven queries in the production CLI, and normalizes the
answers into the shared report format.

## Setup and execution

From the Ewe repository root:

```sh
go build -o /tmp/dewdrop-ewe ./cmd/ewe
python3 evaluation/dewdrop/lanes/ewe/run.py INPUT.json
```

Set `EWE_BIN` to select another separately compiled current Ewe binary. There is
no implicit compiler invocation or installation during a measured fixture run.
Python 3 standard library and the Ewe binary are the only runtime prerequisites;
this lane does **not** call the shared CUE helper. CUE expressions in the snapshot
must therefore be self-contained and accepted by CUE 0.16.1.

To retain the generated program and native proof graphs for inspection:

```sh
EWE_SAVE_PROGRAM=/tmp/snapshot.ewe EWE_SAVE_EVIDENCE=/tmp/ewe-evidence.json \
  python3 evaluation/dewdrop/lanes/ewe/run.py INPUT.json
```

Output on stdout is one JSON report. Missing tools, malformed CUE, non-finite
JSON numbers, incomplete queries, budget exhaustion, and subprocess failures
produce nonzero status and diagnostics on stderr. Each query has a 2,000,000-work
budget and 25-second limit; the whole CLI subprocess has a 29-second hard limit.
The common harness additionally enforces the per-fixture budget.

## Which system does what

| Operation | Implementation |
| --- | --- |
| Schema/type joins; recursive descendants and nested schema closure | Ewe tabled positive relations |
| Allowed-edge reachability and shared dependency intersection | Ewe rules; adjacency excluded by explicit allowed kinds |
| Failure mapping lookup | Ewe join; the host preserves the input override bit by selecting override facts or default-query facts |
| Confirmed failures | Ewe observation predicate requiring `status = "failed"` |
| Quantity positivity | Ewe `entails(quantity, >0)` |
| Role-existence evidence | Ewe positive relation |
| Trace residual arithmetic | Embedded CUE expressions in Ewe facts |
| Per-sample power tolerance | Ewe `entails` against CUE lower and upper bounds |
| Optional per-sample output bounds | Ewe `entails` against inclusive CUE `output_w` bounds; host combines completed sample results |
| Compatible partial candidates and residuals | Ewe `refine`; authoritative exported CUE syntax, never JSON-concretized |
| Established requirements | Ewe `entails`; does not select defaults as evidence |
| Duplicate role IDs and family-specific count requirements | Python finite counts and sums over the supplied snapshot |
| Missing role, cycle, runtime-support, empty mapping and unbalanced-sample verdicts | Python membership/anti-join against **completed Ewe results**, with the contract's completeness rules |
| Report obligations, formatting and deduplication | Python |

There is no Python graph traversal or alternate closure solver. Negative
conclusions are intentionally host-assisted: current Ewe has neither negation
nor aggregation. The host distinguishes missing membership in an incomplete
role list (`unknown`) from missing membership in a complete list (`violated`).
No query result is interpreted until every required Ewe query completes.

## Evidence and limitations

Ewe computes proof graphs for positive answers; `EWE_SAVE_EVIDENCE` retains them.
The normalized report's `detail` fields summarize concrete evidence but are not
native proof graphs. Host-computed absence, counts, and negative verdicts have no
Ewe proof. Native graph spans point into the generated snapshot rather than
original catalog YAML; source-location mapping is not implemented.

The existing entailment implementation is conservative for some CUE theories.
This lane reports what that implementation can establish; it does not silently
replace failed entailment with a more permissive helper. More complicated input
could expose false negatives relative to another public CUE subsumption profile.
Any such disagreement is an evaluation finding, not grounds to upgrade the
production dependency or patch the engine during this comparison.

The input is already resolved and visibility-filtered. This lane neither runs
the simulator nor selects failure culprits, materializes parts, computes override
precedence, or grants access to hidden observations. Trace conclusions concern
the supplied, already time-aligned samples and their declared tolerance only.
They do not prove stability, physical causation, or all possible emergent behavior.

All eleven queries currently evaluate separately, with repeated compilation and
tabling work inside one CLI invocation. This faithfully exercises the current
public interface but is not a scalability claim. Benchmark startup separately
from conclusions about large-catalog performance.

## Adding a second family

A second family supplies more types, schemas, assembly records, and reviewed
`requirements` rows in the same snapshot. No rules or launcher changes are
needed for the existing contract. New kinds of policy or evidence need a shared
contract extension and explicit implementation work; they must not be smuggled
in as a family-specific host traversal.

## Measured baseline and isolated CUE 0.18 migration

Contract v1.1 adds optional inclusive output bounds. The launcher rejects
non-finite or inverted limits, emits a CUE constraint for `output_w`, and asks
the eleventh Ewe query for samples entailing it. Missing samples report unknown;
missing `output_bounds` produces no additional check. Independent probes cover
exact-boundary satisfaction, all-zero output outside a positive operating range,
empty samples, and rejected inverted limits. The all-zero case demonstrates why
balanced power alone does not establish operation.

On 16 October 2026, all **16** shared fixtures passed with the unchanged engine
at `b0d9137`, including semantic residual checks, using Go 1.26.2 on darwin/arm64.
The command was:

```sh
python3 evaluation/dewdrop/run.py --lanes ewe --output /tmp/dewdrop-ewe-validation
```

An isolated `git archive b0d9137` copy then changed its CUE dependency to exactly
`v0.18.0-rc.1`. No production core file or dependency was edited. The direct
dependency upgrade **failed to compile**:

```text
internal/resolve/cue.go:119:46: e.base.Files[0].LanguageVersion undefined
internal/resolve/cue.go:120:61: e.base.Files[0].LanguageVersion undefined
```

CUE removed that `ast.File` field. The smallest adaptation used the corresponding
public source-position API in both places:

```diff
- e.base.Files[0].LanguageVersion
+ e.base.Files[0].Pos().LanguageVersion()
```

This retains the parsed source file's effective language version and existing
empty-file/version fallback, rather than hardcoding 0.18 or dropping the version
check. CUE 0.18 documents `token.Pos.LanguageVersion()` as returning the version
recorded by the parser in the position's owning token file. A public
`build.Instance.LanguageVersion()` also exists, but reports the module-declared
version; the source-position replacement follows the old contract more closely.

The exact disposable-copy change, including Go's transitive module updates and
checksums, is retained in [cue018-migration.patch](cue018-migration.patch). This
is experimental migration evidence, **not an applied production upgrade**.

After that adaptation:

```sh
go test -mod=mod ./internal/engine ./internal/parser ./internal/resolve ./cmd/ewe
go build -mod=mod -o /tmp/dewdrop-ewe-cue018 ./cmd/ewe
```

All four package suites passed, including existing default/field-presence,
whole-variable equality, entailment, imported-schema, source-version, budget,
and CLI supervision checks. The CLI subprocess build initially needed a retry
with access to the Go build cache; that sandbox failure was not a semantic
regression. With this adapted binary:

```sh
EWE_BIN=/tmp/dewdrop-ewe-cue018 python3 evaluation/dewdrop/run.py \
  --lanes ewe --output /tmp/dewdrop-ewe-cue018-validation
```

All **16** shared fixtures passed again. These gates establish preservation of
the exercised baseline; they do not establish integration of every new CUE
feature, full repository compatibility, or production upgrade readiness.

### Experimental functions expose an additional integration gap

The retained [cue018-probes](cue018-probes/) use a CUE 0.18 module and a native
function in a `.cue` file carrying `@experiment(functions)`. Run each with the
adapted binary:

```sh
/tmp/dewdrop-ewe-cue018 run --json evaluation/dewdrop/lanes/ewe/cue018-probes/imported-value.ewe
/tmp/dewdrop-ewe-cue018 run --json evaluation/dewdrop/lanes/ewe/cue018-probes/imported-entails.ewe
/tmp/dewdrop-ewe-cue018 run --json evaluation/dewdrop/lanes/ewe/cue018-probes/direct-functions.ewe
```

Observed outcomes:

| Probe | Outcome |
| --- | --- |
| Imported native function invoked in an Ewe fact | Exit 0; displayed result `10`; exported syntax retains the function expression |
| Same returned value tested with Ewe `entails(value, 10)` | Exit 1: `normalize CUE description: let[].#x: function syntax requires @experiment(functions)` |
| Native function literal directly inside an Ewe `cue` expression | Exit 1 at parse time: `CUE expression: function syntax requires @experiment(functions)` |

The retained failure occurs because Ewe's expression parsing and exported-value
normalization do not carry the per-file functions experiment through those
boundaries. Simply compiling against CUE 0.18 is therefore insufficient to use
its experimental functions throughout relational reasoning. Integrating the
experiment would need explicit parser/normalization policy and regression tests
for function-bearing values, imports, residual serialization, and entailment.
That work was deliberately not implemented during the four-lane comparison.

The coordinator subsequently reran the strengthened v1.1 corpus with both
baseline and migrated binaries: all **17** fixtures passed, including the
all-zero converter operating-contract violation. The migrated run is archived
at [ewe018-acceptance.json](../../results/ewe018-acceptance.json).
