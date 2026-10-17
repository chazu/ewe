# Matched follow-up results

**All four systems passed both targeted trials. The corrected scored round found no correctness winner and no need for post-score repairs. CUE remains the simplest first integration to try for Dewdrop authoring contracts; the evidence still does not justify expanding Ewe or adopting Logtalk.** Prolog remains a credible alternative when the work becomes primarily relational.

These results cover a real catalog-authoring task and audits of a coupled subsystem with compiled source faults. They do not establish a statistical ranking of LLM productivity or a guarantee about every possible binding.

## Results at a glance

| System | Real authored models | Initial blind cases | Final cases | Source faults detected | Healthy controls | Scored repair required |
| --- | --- | --- | --- | --- | --- | --- |
| SWI-Prolog | 2/2 build | 20/20 | 20/20 | 5/5 | Both accepted | No |
| CUE 0.18 RC | 2/2 build | 20/20 | 20/20 | 5/5 | Both accepted | No |
| Ewe with CUE 0.16.1 | 2/2 build | 20/20 | 20/20 | 5/5 | Both accepted | No |
| Logtalk on SWI-Prolog | 2/2 build | 20/20 | 20/20 | 5/5 | Both accepted | No |

Every arm received the same revision opportunity and elected to retain its initial source unchanged. The final source hashes and test results are independently recorded in [integrity-final.json](results/integrity-final.json). Initial and final reports, construction evidence, and command logs are under [results/initial](results/initial/) and [results/revision](results/revision/). Frozen implementations are under [submissions](submissions/).

The 20 cases per arm comprise ten trace scenarios, five independent author projections, the arm's own constructed projection, and four malformed-input probes. The real catalog build and raw authoring checks are additional gates. Correctness requires the complete expected check set and verdicts, not merely finding one error somewhere.

## How the comparison was kept matched

- Four new agents received no conversation history, earlier recommendation, peer code, or earlier scores. The same inherited model configuration was requested, without per-arm overrides.
- Task text, examples, source/reference excerpts, tools, public data, and initial file hashes were identical. Only the assigned language, capsule path, and opaque arm ID differed.
- All tools were installed/built before dispatch. Agents ran sequentially in seeded order: Prolog, CUE, Ewe, Logtalk. Runtime timings were not used to rank development productivity.
- Each initial round allowed 25 logged shell invocations. Every arm received one revision round of ten invocations only after all initial submissions were frozen. There was no private coaching or extra repair round.
- Initial command counts were 8, 16, 13, and 10 respectively; revision counts were one each. These demonstrate budget compliance, not a reliable measure of effort: one command may contain many edits or tests, and reasoning/token usage was not measured.
- The hidden corpus, expected predicates, grader, and public requirements were hashed before dispatch. Source-level faults were executed and their hit counters verified. Mutation identities were absent from participant inputs.
- Logtalk implemented its own native policies. It did not receive or reuse the Prolog participant's source.

The platform does not provide per-agent OS file isolation or enforceable equal token budgets. Read restrictions were explicit protocol, with file-integrity and logged-command checks. Stochastic output, pretraining familiarity, and unobserved reasoning effort remain uncontrolled. This is a matched engineering sample with one scored agent per system, not proof that one language makes LLMs more productive.

## Why there is an excluded pilot

The pilot also passed its functional checks, but review found an error in the coordinator's CUE reference: it named `math.Min/Max`, which the pinned RC does not expose. The participant discovered and worked around it. That imposed avoidable work on one arm, so the pilot was excluded from effort comparisons.

The reference was corrected to `list.Min/Max` and executed with the pinned CLI; the function/minimum/maximum/absolute-value results are retained in [reference-smoke.json](results/reference-smoke.json). The pilot also exposed ambiguous combined missing-phase/violation semantics. The scored specification now explicitly preserves an established violation even when another required phase is missing, and includes a corresponding held-out control.

All four scored agents were fresh and received the corrected package. Pilot sources and evidence remain under [results/pilot](results/pilot/) and [submissions/pilot](submissions/pilot/), rather than being silently discarded or mixed into the scored results.

## Trial 1: catalog authoring

Each participant authored two `coolant_pump` models (30 kPa / 0.0002 m3/s and 60 kPa / 0.0004 m3/s), an eight-role latent schema, a five-mechanism failure profile, and explicit instance selection. This reused an existing Go component type and binding; it was not a new Go type implementation.

The independent host loaded the real catalog plus each addon, built both variants through the normal preparation and factory path, read their actual binding ratings, and invoked the real anatomy resolver for all five mechanisms. Every arm produced the requested ratings and attachments. All ten materializations per arm contained the correct role/type set and a culprit in the applicable candidate set. Raw files were also checked for explicit quantities, required flags, cause weights, fallback mappings, and references.

The auditors were separately tested on altered projections: wrong head, missing role, wrong candidate mapping, and an invalid materialized culprit. All four detected the expected discrepancies. The task was tightly specified and both models reused existing behavior; this does not show performance on loosely specified component design or new binding implementation.

### Real preflight finding: model anatomy metadata is not applied

The most consequential authoring finding occurred while checking the common fixture: `Model.LatentSchemaID` is validated, but the inspected `Model.ApplyTo` does not transfer it into `ComponentSpec.LatentAnatomy`. Construction consequently selected the type's `std_coolant_pump` schema despite the custom model declaration. The [preflight projection](results/preflight-model-latent-gap.json) records that mismatch and the larger default part set.

Before either round started, all agents received the same workaround: supply explicit instance-level `latent_anatomy`. The real construction path then selected the authored schema. This limitation was not hidden from one arm, and no production fix was included in the trial.

This is a concrete example of why catalog shape validation alone cannot establish that authored features reach runtime behavior. A separate declaration-to-construction check is necessary regardless of checker language. Fixing and regression-testing that Go propagation path is a more immediate improvement than expanding Ewe.

## Trial 2: actual source faults and coupled dynamics

The fixture runs the production motor electrical binding/dynamics, mechanical coupling, pump and fluid solver, heat exchanger, and thermal integrator. Its coordinator-owned schedule includes active operation, supply loss and coast-down, recovery, pump failure, and restoration at dt=0.01s and dt=0.005s. Thermal capacities and heat-flow signs are explicit. This is a coupled subsystem with one-way flow-dependent heat transfer, not a complete bidirectional ship model or the production repair dispatcher.

| Compiled source mutation | Confirmed executions | Contract that exposed it |
| --- | --- | --- |
| Constructor ignores authored pump head and uses 50 kPa | 2 constructor calls | Pump affinity/rating consistency |
| Failed pump continues producing head | 600 failed-state visits | Pump affinity and failure response |
| Cold side receives twice the transferred heat | 3,000 nonzero transfers | Heat balance |
| Stream-capacity limit is bypassed | 600 zero-stream visits | Stream transport limit |
| Thermal integrator doubles dt | 3,600 integration steps | Per-node thermal energy update |

All four auditors detected every exercised fault and accepted both clean parameter settings. They also handled missing observations, combined missing/violated evidence, equal-dt comparison, and malformed input according to the same specification. Exact patches, hashes, hits, and expected checks are retained in [hidden-manifest.json](results/hidden-manifest.json).

The doubled-dt mutation is instructive: both time-step runs can agree closely with one another while both implement the wrong evolution rate. The independent per-step energy equation caught it. Convergence checks complement physical contracts; they do not replace them.

## What each system contributed

| System | Native work observed | Additional work |
| --- | --- | --- |
| CUE 0.18 RC | Native functions, shape validation, arithmetic, collection checks, evidence precedence, grouping, and report construction | Python JSON/process transport |
| Prolog | All policy predicates, arithmetic, collection/grouping checks, validation, and reports | Python JSON/process transport |
| Ewe | Entailment-based classification over embedded CUE policy expressions | Python input validation, finite grouping/projection, coverage checks, and report assembly |
| Logtalk | Its own policy object, arithmetic, grouping, validation, and reports | Python transport/shape checks and a small SWI loading bridge |

Ewe passed, but most policy computation in its submission lives in embedded CUE expressions. This workload did not need recursive alternative derivations or open CUE-valued answers, so it did not demonstrate an incremental benefit from Ewe's distinctive machinery. Logtalk also passed independently, but this task did not demonstrate a maintenance advantage from its object/interface layer.

The implementations differ in verbosity, diagnostics, host glue, and local debugging history. Those are inspectable in their `NOTES.md` and source. Source-line counts, command counts, and self-reported local test counts are not treated as productivity scores.

## Recommendation

1. Add declaration-to-runtime checks for anatomy attachment and parameter consumption, beginning with the observed model-schema gap.
2. Try CUE contracts and discrepancy reports for catalog authoring, retaining actual Go execution for physical acceptance. CUE 0.18 native functions were exercised successfully; no forthcoming Go bridge was assumed.
3. Keep Prolog as an available relational alternative if recursive audits become difficult to express or maintain. No need to deploy both by default.
4. Keep Ewe stable. A separate real task requiring open constrained alternatives and explanations would be needed to justify further development.
5. Add Logtalk only when reusable policy interfaces solve demonstrated maintenance problems.

The matched trials support feasibility and defect-detection capability. They do not establish a general LLM-productivity winner. Full-ship transients, long-run manufacturer statistics, a new Go binding authored from scratch, repair/persistence semantics, and player-visibility enforcement remain outside this result.
