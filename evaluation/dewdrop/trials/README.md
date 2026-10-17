# Matched authoring and binding trials

This follow-up uses fresh, sequential agents with identical public inputs and a pre-frozen independent grader. Read [PROTOCOL.md](PROTOCOL.md) for the controls and the limits of what can be claimed about fairness. The two tasks are specified in [public/TASK.md](public/TASK.md).

The completed [scored results](RESULTS.md) distinguish the corrected matched round from an excluded pilot. All four corrected submissions passed the common cases without post-score source changes.

The comparison keeps four treatment arms: CUE 0.18 RC, Ewe, SWI-Prolog, and Logtalk. Existing Dewdrop validation is a mechanical baseline, not an additional language arm. Unlike the first comparison, the Logtalk agent receives no peer Prolog implementation and no agent inherits earlier findings.

## Artifacts

- `public/`: identical requirements, references, healthy traces, worked example, and logging/probe launchers supplied to every participant.
- `host/`: Go program that builds authored models through the actual Dewdrop pipeline and executes the coupled subsystem using production binding/solver code.
- `prepare_runtime.py`: source-level fault overlays and hit-count capture. This code and its outputs were hidden from participants.
- `oracle.py`, `grade.py`: independent expected predicates and scoring, frozen before dispatch.
- `results/protocol-manifest.json`: randomized order, common hashes, tool hashes, source versions, and opaque capsule IDs.
- `submissions/`: frozen initial/revision sources, without installed tool caches.
- `results/initial/` and `results/revision/`: per-arm construction evidence, reports, command logs, and scores.

Raw stdout/stderr are bundled in each round's `raw-reports.tar.gz`; entries retain their arm/case paths. The excluded pilot, including all its source and input bytes, is bundled in `results/pilot-evidence.tar.gz`. Archive SHA-256 values are in `results/archive-hashes.json`. Bundling was byte-verified before removing duplicate loose reports; replay uses the retained cases and frozen submissions, not these archives.

An integrity claim here means the recorded common files and submitted sources matched their hashes. Per-agent file access was restricted by explicit protocol, not a security sandbox. The shell launcher enforces equal invocation allowances, but the platform does not expose enforceable equal token budgets. Those limitations preclude claiming an absolutely bias-free or statistically definitive language ranking.

## Rebuilding the runtime lab

Use the parent evaluation's setup instructions for CUE, Ewe, Prolog, and Logtalk. A local Tartan checkout containing the pinned revision is needed to rebuild the Go lab:

```sh
python3 evaluation/dewdrop/trials/bootstrap.py --tartan /path/to/tartan
```

This recreates ignored temporary source copies and adds execution counters. It does not modify the Tartan checkout. Source-level mutants use Go overlays against those copies. The common host can then project an authored addon:

```sh
evaluation/dewdrop/trials/.cache/trial-host author \
  evaluation/dewdrop/trials/.cache/tartan/catalog /path/to/addon/catalog
```

After the parent evaluation tools and frozen runtime host are available, replay the archived final implementations with:

```sh
python3 evaluation/dewdrop/trials/replay.py
python3 evaluation/dewdrop/trials/verify_ledger.py
```

Replay creates temporary capsules and checks the archived implementations against the recorded cases. It is explicitly not a fresh blinded agent experiment. Ledger verification also checks original live capsule inputs when those temporary directories still exist.

`prepare_runtime.py` deliberately writes a fresh corpus and oracle manifest. Do not run it merely to inspect historical results; doing so replaces evidence inputs. Likewise, `prepare_capsules.py` starts new capsules and a new protocol manifest rather than replaying the recorded agent experiment.

## Scope

The authoring task creates two real pump models, anatomy, and failure policy on an existing component type. It does not add a new Go type or implement a new binding. The runtime task uses a coupled motor/pump/fluid/heat-exchanger/thermal subsystem with an explicit schedule, not an entire ship or production repair dispatcher. A power-off motor is allowed to coast.

The preflight artifact [preflight-model-latent-gap.json](results/preflight-model-latent-gap.json) records a real wiring gap: the model declares a custom latent schema, but construction uses the type's default. All arms receive the same explicit-instance workaround before starting. The production defect was not fixed as part of the comparison.
