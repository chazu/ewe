# Dewdrop four-system evaluation

Four different subagents implemented the CUE, Ewe, Prolog, and Logtalk lanes against one coordinator-owned contract and frozen expected results. Logtalk deliberately reuses the Prolog solver: it evaluates the benefit of interfaces and policy composition, not an independent fourth reasoning engine.

Read the [measured results](RESULTS.md), [comparison contract](CONTRACT.md), and [larger evaluation plan](../../docs/design/dewdrop-evaluation.md).

## Run the comparison

Requirements: Python 3.9+, Go 1.26.2+, SWI-Prolog, and Logtalk. Tested versions are SWI-Prolog 10.0.2 and Logtalk 3.102.0. On macOS the latter two can be installed with `brew install swi-prolog logtalk`.

From the Ewe repository root:

```sh
python3 evaluation/dewdrop/setup.py --install-cue
python3 evaluation/dewdrop/run.py
python3 evaluation/dewdrop/tools/test_harness.py
```

Setup installs the exact CUE `v0.18.0-rc.1` CLI to `/tmp/dewdrop-cue-018-bin`, builds the baseline Ewe CLI at `/tmp/dewdrop-ewe`, and builds the shared public-CUE helper. It does not change the global CUE CLI or Ewe's production module dependency. Omit `--install-cue` on subsequent runs when the isolated CLI exists. `DEWDROP_CUE` and `EWE_BIN` can override those executable paths. The CUE lane additionally supports `DEWDROP_CUECHECK`; Prolog/Logtalk use `CUECHECK`. Logtalk initializes only its ignored lane-local user directory.

The normal comparison uses checked-in snapshots; it does not require Tartan or execute new simulation mutations. Each fixture/lane has a 30-second process-group deadline. Missing tools, unknown case filters, missing checks, bad reports, non-finite inputs, non-equivalent residuals, and incomplete execution cannot become a successful empty result.

```sh
python3 evaluation/dewdrop/run.py --lanes cue prolog --cases real_catalog allzero_converter
swipl -q -s evaluation/dewdrop/lanes/prolog/tests.pl -g run_tests -t halt
python3 evaluation/dewdrop/lanes/logtalk/test.py
```

Reports and raw stdout/stderr are written to ignored `results/latest/`. The reviewed run is archived in [results/acceptance.json](results/acceptance.json), with a baseline report from each lane under [results/examples](results/examples/).

## Where the inputs came from

The [Go exporter](tools/exporter/main.go) imports Dewdrop's actual catalog, anatomy resolver, converter bindings, and electrical solver from a sibling Tartan checkout. It also calls the normal preparation pipeline for the orbital thermal configuration, preserving model resolution for dependency extraction. It never edits Tartan.

```sh
python3 evaluation/dewdrop/tools/capture.py --output /tmp/new-dewdrop-capture.json
# Or select a different checkout explicitly:
python3 evaluation/dewdrop/tools/capture.py --tartan /path/to/tartan --output /tmp/new-dewdrop-capture.json
```

The capture contains four real anatomy schemas, actual resolver output, resolved power/drive dependencies, and real constructor-level converter/solver measurements across normal, input-loss, recovery, disabled, failed, restored, and light-load operating points. Raw transients are retained; only settled samples feed the balance and output-range checks. Status toggles are fixture controls, not the production repair lifecycle. Timestamps label steps; this capture is not a variable-time-step integration test.

Authored quantity presence is read alongside typed catalog data so an explicit zero can be audited rather than conflated with an omitted default. Current runtime child objects all lack nested anatomy. If that changes, the exporter refuses the old coarse capability projection instead of treating one supported child as proof that every nested schema is supported.

Source revision and aggregate input hashes are in [source-capture.provenance.json](fixtures/source-capture.provenance.json). A second capture reproduced the frozen data exactly as JSON values. A differently ordered or newly edited Tartan tree must be recaptured and reviewed, not silently compared to stale expectations.

## Corpus and independent expectations

[make_fixtures.py](tools/make_fixtures.py) produces labeled variants and a separate finite reference result. It includes manually specified mutation assertions: missing versus unknown bearings, cyclic anatomy, profile replacement, removal of shared power support, power imbalance, and a completely dead but conserving converter. Expected CUE candidate verdicts are authored independently of the lane outputs. Semantic residual equivalence is checked in both directions through the public CUE API, so arbitrary concretization fails.

Fixtures and expected reports are hash-pinned by [manifest.json](fixtures/manifest.json). The runner never regenerates them. To intentionally change the corpus, review the source capture and contract first, then run:

```sh
python3 evaluation/dewdrop/tools/make_fixtures.py
```

Synthetic overrides, missing roles, cycles, altered measurements, and independent-power rewiring are explicitly labeled. They are not claimed to be defects found in the real catalog. Profile override coverage is synthetic; no applicable real profile override was captured for the selected pump. `runtime_nested` findings on the real fixture are actual capability gaps under the test policy, not synthetic defects.

## Lane ownership and boundaries

| Lane | Native work | Host or reused work |
| --- | --- | --- |
| [CUE](lanes/cue/README.md) | CUE 0.18 functions, concrete shape checks, joins/counts, discrepancy verdicts, arithmetic/output checks | Python graph closure and shared CUE-expression helper |
| [Ewe](lanes/ewe/README.md) | Recursive relations, entailment/refinement, candidate residuals, per-sample CUE constraints, supporting graphs | Finite counts, anti-joins, report construction |
| [Prolog](lanes/prolog/README.md) | Tabled closure, all domain-check predicates, coverage, arithmetic, witness summaries | JSON transport and shared CUE-expression helper |
| [Logtalk](lanes/logtalk/README.md) | Protocol/category, policy objects, coverage-safe composition, policy tests | Same Prolog solver and CUE transport |

The shared helper is Go with public CUE **0.16.1** APIs, not the forthcoming function bridge. It uses conservative raw subsumption and does not choose defaults as evidence. Ewe preserves its own native entailment/refinement path. RC-native functions are exercised in the CUE lane. Ewe's separate isolated 0.18 migration and function-boundary probes are retained in its lane; they do not alter production code.

## Scope

This is the first completed, bounded comparison, covering the initial authoring/relationship exercise and settled binding admission. It is not the entire larger research plan. Full-ship numerical perturbations, source-level fault mutation campaigns, long-run statistical manufacturer effects, independently enforced player visibility, and a controlled multi-trial LLM authoring experiment remain unmeasured. See [RESULTS.md](RESULTS.md) for the decision supported by current evidence.
