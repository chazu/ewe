# Matched Dewdrop follow-up trials

Status: protocol fixed before agent dispatch. Date: 16 October 2026.

Corrected scored round: a pilot is retained under results/pilot and submissions/pilot but excluded from effort comparisons. Its shared CUE reference incorrectly named math.Min/Max, and combined missing-phase/violation precedence was ambiguous. The corrected reference was executed before dispatch; precedence is now explicit. Four new agents receive the corrected common package, without pilot code or results, under the same budgets and order policy.

## Fairness controls

Four **new** agents, with no inherited conversation, complete the same pair of tasks. Their assignments differ only in the selected checker language (CUE 0.18 RC, current Ewe, SWI-Prolog, or Logtalk on SWI-Prolog), capsule path, and opaque arm identifier. They do not receive earlier scores, recommendations, peer code, hidden traces, or evaluator source. Logtalk receives no Prolog submission to reuse in this trial.

Every capsule starts with the same byte-identical task, examples, reference excerpts, public data, tool launcher, and source excerpts. Tool versions, budgets, prompts, input hashes, and submission hashes are recorded. Binaries/dependencies are built before dispatch. Agents run sequentially in a fixed seeded random order; elapsed time is recorded as context, not used to rank performance.

Each agent gets one initial implementation turn, at most 25 shell invocations through the common logged launcher, no delegation, no external search, and no private coordinator coaching. All receive exactly one additional revision turn, at most 10 shell invocations, after **every initial submission is frozen**. Feedback uses the same schema and policy for every arm; revealing an arm's own failures is permitted, peer results and hidden mutation identities are not. No extra repair turns are granted to a failing arm. Tool/infrastructure failures attributable to the coordinator invalidate the affected round rather than consuming one arm's budget.

Language-specific constraints and host-adapter effort are part of the treatment. Native domain validation is required; launchers may handle serialization and process execution. Host reasoning must be disclosed and is scored as host work, not a native language feature.

These are matched engineering trials, not proof that agents are identical. The platform does not expose a hard per-agent token cap or an OS-isolated filesystem for each agent. The shell budget is enforced by the capsule launcher, read restrictions are explicit instructions, and out-of-capsule access would invalidate the affected arm if observed. Model randomness, unobserved reasoning effort, OS scheduling, and pretraining familiarity remain uncontrolled. No population-wide productivity ranking will be inferred from one agent per arm.

## Tasks and scored outputs

1. **Authoring:** add two real Dewdrop pump models, a latent schema, and a failure profile to an overlay catalog. They must build through the existing preparation/factory path, retain ratings, materialize expected parts, and attribute failures to valid roles. No production-source changes are permitted. Agents also implement a native authoring auditor over the common structural projection.
2. **Binding checks:** implement the same structured checks over traces from actual Go motor, pump, fluid solver, heat-exchanger, and thermal-integrator code. The hidden evaluation compiles source-level mutants and verifies hit counters. Healthy varied-rate runs and dt/dt/2 controls prevent rejection of legitimate behavior.

All decisions refer to a frozen public requirements file. Expected checks are calculated independently of submissions. Report complete check sets with satisfied/violated/unknown and concrete witnesses; a successful empty report is not a pass. Unknown, unsupported, malformed, and timeout outcomes cannot count as conformance.

Both initial and revised submissions are archived. Score semantic correctness, missed defects, false positives, requirements actually exercised, source locations/evidence quality, changed artifacts, number of repair rounds, and explicit host dependencies. Existing Dewdrop validation is also run as a mechanical baseline; no unassisted-agent productivity comparison is claimed.

## Mutation and acceptance separation

The coordinator prepares source overlays, expected verdicts, hidden cases, and acceptance code before dispatch and records their hash. Agent capsules contain only public healthy traces and an intentionally simple worked violation example. Hidden mutation labels are stripped from trace inputs. Every source mutation has an execution counter; an unhit mutation is excluded as unexercised, never called a successful detection.

Authoring acceptance checks public requirements through the actual catalog/model/anatomy/build APIs. The trace oracle checks physical relations independently of the submitted checker. A disagreement is retained and investigated without changing the frozen requirements to favor an arm. If a fixture or oracle is wrong, invalidate the comparison and rerun all affected arms under the same correction policy.

## Boundaries

The runtime fixture is a coupled subsystem using production bindings and solvers with an explicit coordinator-owned schedule. It is not a complete ship or the production repair/facade lifecycle. Source overlays alter only frozen temporary copies; the user's Tartan checkout remains untouched. Source-level fault detection establishes exercised contract coverage, not universal numerical correctness or interesting gameplay.
