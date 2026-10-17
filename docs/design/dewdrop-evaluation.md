# Evaluating CUE, Ewe, Prolog, and Logtalk for Dewdrop

Status: analysis and proposed evaluation plan, 16 October 2026. No Dewdrop integration or comparative benchmark is implemented by this document. The comparison covers CUE 0.18.0-rc.1, the current Ewe milestone, SWI-Prolog, and Logtalk on the same SWI-Prolog backend. Lean, TLA+, and Bend are outside this evaluation.

Implementation update: the [first bounded comparison](../../evaluation/dewdrop/README.md) is now runnable, with [measured results and remaining gaps](../../evaluation/dewdrop/RESULTS.md). It covers 17 shared fixtures and limited settled binding admission; it does not complete every phase below or establish a controlled performance/productivity benchmark.

## Decision to make

Determine which tools reduce the effort of authoring, checking, and extending Dewdrop while preserving its intended emergent behavior. Do not assume that Ewe should survive the comparison or that Dewdrop needs another runtime language.

The working recommendation is:

- Evaluate CUE as the baseline for component and configuration contracts.
- Compare Ewe and Prolog on relational audits, incomplete descriptions, and explanations.
- Evaluate Logtalk's incremental benefit over the same Prolog rules: reusable interfaces, policies, and tests.
- Keep Go responsible for numerical simulation, authoritative state changes, deterministic sampling, and the existing execution harness.
- Defer Ewe's proposed operational language. Neither this experiment nor the Go-function bridge justifies adding processes, effect dispatch, or resource reconciliation.

The test for emergence is: **authored differences reach the simulation, interact through declared mechanisms, produce observable consequences, and remain consistent through failure, inspection, and repair.** Valid syntax and attractive catalog descriptions are insufficient evidence. These checks can establish specific properties and catch regressions; they cannot guarantee interesting gameplay or all possible emergent outcomes.

## Evidence and current boundaries

The discussion examined Ewe at `b0d9137` and the Tartan working tree, whose HEAD was `5c401868` when this document was written. These are source-inspection anchors, not immutable captures of all working-tree content. The Tartan GitNexus index was 114 commits behind; relevant implementation paths were read directly. Links into Tartan below assume sibling `ewe` and `tartan` checkouts.

During the preceding review:

- Ewe's engine, CLI, and `pkg/cuefunc` tests passed. The six-query milestone produced the expected results, including its intentional incomplete sixth query.
- Dewdrop's anatomy and catalog package tests passed.
- A read-only scan found 44 latent schemas, no dangling role names in their `failure_role_candidates`, and nine schema-to-schema links through part types with their own latent schemas. These counts are a snapshot, not a complete catalog audit.
- The installed CUE CLI and Ewe dependency were both 0.16.1. CUE 0.18 behavior was researched from release notes, not exercised locally. SWI-Prolog and `logtalk_tester` were not found on the inspected shell PATH; that is not proof they are absent from the machine.

Important implementation boundaries:

| Existing mechanism | Evidence | Consequence for the evaluation |
| --- | --- | --- |
| Catalog parameters pass through model resolution, topology generation, binding specs, factories, and state initialization | [Catalog contract](../../../tartan/docs/dewdrop-catalog-contract.md), [preparation pipeline](../../../tartan/internal/dewdrop/simbuilder/prepare.go) | Validate the resolved descriptions and retain checks that values actually reach Go consumers. |
| Internal parts are materialized deterministically and carry forensic state | [Anatomy resolver](../../../tartan/internal/dewdrop/anatomy/resolver.go), [failure materialization](../../../tartan/internal/dewdrop/simulation/failure_anatomy.go) | Do not mistake decomposition for insertion of new electrical, thermal, or fluid networks. |
| Child creation does not attach the child type's latent schema | [createSubcomponent implementation](../../../tartan/internal/dewdrop/anatomy/resolver.go) | Distinguish catalog-declared recursive anatomy from runtime-supported recursive inspection. |
| Failure-profile internal causes override schema defaults | [EffectiveFailureCandidates](../../../tartan/internal/dewdrop/anatomy/internal_causes.go) | The shared fixture adapter must preserve that precedence, including existing fallback behavior. |
| Failure symptoms and effects can be reserved metadata rather than active runtime behavior | [Failure mechanism contract](../../../tartan/internal/dewdrop/component/catalog/failure_mechanism.go), [failure-plan compilation](../../../tartan/internal/dewdrop/component/catalog/failure_plan.go) | Do not infer active behavior from the presence of a descriptive block. |
| Two pump motors in the orbital thermal example share an electrical bus | [Orbital thermal control](../../../tartan/catalog/simulations/orbital_thermal_control.yaml) | A useful real example of shared dependencies; it does not alone prove a particular hydraulic failure trajectory. |
| Existing tests cover trajectories and durable failure transitions | [Trajectory tests](../../../tartan/internal/dewdrop/testharness/runner/trajectory_golden_test.go), [failure durability tests](../../../tartan/internal/dewdrop/simulation/failure_durable_test.go) | Extend existing evidence collection instead of constructing a second simulator. |

Ewe's implemented evaluator supports positive recursive relations, CUE-valued arguments, conservative entailment, refinement, immutable parameterized objects, explanations, and bounded search. It does not currently provide general negation, aggregation, arbitrary CUE-domain enumeration, or direct effectful calls during query evaluation. See the [engine contract](../../internal/engine/README.md). Its public Go-function adapter is separate from relational evaluation.

## CUE 0.18 release-candidate assumptions

Use `v0.18.0-rc.1` as an exact experimental baseline, with the module language version and enabled experiments recorded. Recheck the release status at implementation time; do not silently substitute a newer version.

| Feature | Relevance to Dewdrop | Qualification |
| --- | --- | --- |
| Experimental native function literals and types, closures, partial application, constrained results | Reusable rating calculations, component-family templates, and validators | Introduced in alpha.2; requires the functions experiment. |
| Function composition through unification | Combine compatible family and specialized function contracts | Alpha.3 behavior; this is not tabled relational recursion. |
| Strict embedding, explicit spread, postfix aliases, and `self` | More deliberate field boundaries and reusable descriptions | Language-version changes require migration checks. |
| Ongoing `try` and short-circuit experiments | Potentially clearer handling of optional authoring data | Check actual RC behavior; optional data must not hide invalid data. |
| Better reporting of hidden/imported errors, incomplete values, and multiple input-document errors | More useful feedback for generated catalog content | RC.1 validation improvements. |
| Go-function adaptation and plugin work recorded in the changelog | Potential reuse of host-side calculations and validators | Supported public API, packaging, availability, and distribution terms remain unverified for this use. |

Sources: [alpha.2 notes](https://github.com/cue-lang/cue/releases/tag/v0.18.0-alpha.2), [alpha.3 notes](https://github.com/cue-lang/cue/releases/tag/v0.18.0-alpha.3), [RC.1 notes](https://github.com/cue-lang/cue/releases/tag/v0.18.0-rc.1).

CUE gets full credit for its native functions in this evaluation. The Go bridge is a separate feasibility track, not an assumed delivered dependency. If unavailable, use the existing public Go embedding APIs and an explicit helper boundary. Attribute helper logic to Go rather than crediting CUE with an algorithm merely because CUE can invoke it.

CUE unification is not last-writer-wins overriding. Initially validate output from Dewdrop's existing model resolver. Do not change instance/model precedence during this comparison. Similarly, retain the existing unit-normalization boundary; CUE does not infer physical dimensions from arbitrary numeric field names. See [unification](https://cuelang.org/docs/tour/basics/unification/) and [defaults](https://cuelang.org/docs/howto/specify-a-default-value-for-a-field/).

## Comparison matrix

Ratings describe expected suitability, not measured results. All four require Dewdrop-specific contracts and integration.

| Development task | CUE 0.18 RC | Current Ewe | SWI-Prolog | Logtalk on SWI-Prolog |
| --- | --- | --- | --- | --- |
| Reject malformed component descriptions | Strongest direct fit: closed shapes, required fields, bounds, alternatives | CUE already provides this underneath | Explicit validation predicates required | Same predicates, organized into validator objects |
| Reuse component-family contracts | Unification and native functions | CUE plus parameterized reasoning objects | Relations and reusable predicates | Protocols/categories add interface and policy reuse |
| Validate role counts and failure-role references | Strong for finite, explicit structures | Positive joins work; missing coverage needs host comparison | Strong for joins, counts, and completeness-qualified absence | Same, with reusable family policies |
| Audit recursive anatomy and cycles | Bounded expansion or host traversal | Strong: recursive relations and proof graphs | Strong: tabled recursive relations | Same backend capability, additional organization |
| Trace cross-domain dependencies | Local connection contracts; deeper graph algorithms need helpers | Strong for paths and shared support | Strong for graph queries and aggregation | Same |
| Find declared behavior without execution evidence | Validate an exported coverage report | Join declarations and established evidence; host computes missing obligations | Strong coverage-query fit | Same |
| Preserve possible versus established diagnoses | Structured constraints; application defines the evidence boundary | Built-in entailment/refinement distinction and immutable snapshots | Requires explicit evidence predicates and result conventions | Same, with observation-source interfaces |
| Return incomplete component or repair candidates | Strong structured partial descriptions | Strong across relational alternatives while retaining CUE values | CLP supports particular domains; full CUE semantics need integration | Same |
| Generate test inputs and alternatives | Defines valid domains and concrete templates; not a general enumerator | Derives alternatives from finite supplied facts; no arbitrary domain enumeration | Strong relational/constraint-generation fit | Same, plus property-based test tooling |
| Validate numerical binding behavior | Check exported samples/summaries; Go executes the binding | Query trace facts and explain related events | Trace predicates and test generation | Reusable trace/test policies |
| Explain a violation with supporting facts | Native diagnostics plus a structured-result adapter | Derivation graphs are native; absence witnesses are additional work | Build explicit witness records | Same, packaged behind interfaces |
| Minimize integration and maintenance cost | Strong existing Go integration | Go implementation, but a new language to maintain | Additional runtime and fact conversion | Prolog integration plus another organizational layer |

The sources support the capabilities, not the rankings: [CUE validation](https://cuelang.org/docs/concept/how-cue-enables-data-validation/), [SWI-Prolog tabling](https://www.swi-prolog.org/pldoc/man?section=tabling), [constraint programming](https://www.swi-prolog.org/pldoc/man?section=clp), [tabling with constraints](https://www.swi-prolog.org/pldoc/man?section=tabling-constraints), [Logtalk protocols](https://logtalk.org/manuals/userman/protocols.html), and [lgtunit](https://logtalk.org/library/lgtunit_0.html).

Logtalk should be evaluated as an incremental layer over identical Prolog logic, not credited with a different solver. Its testing facilities include property-based, determinism, and coverage support. The comparison must still execute the Go simulation rather than only test a logical reimplementation of it.

## Discrepancy deltas: express the mismatch as data

### Terminology

We use **discrepancy delta** for the structured mismatch between a required shape or contract and the actual data or behavior: what is established to be missing, unexpected, or conflicting. Unresolved obligations accompany that delta separately; uncertainty is not itself an established discrepancy. This is the document's chosen terminology, not a claim that the phrase has one universally standardized definition.

A **constraint-violation relation** is one way to represent the discrepancy delta: each answer identifies a requirement violated by a particular subject, with a witness. **Violation query** names the query computing it; **violation view** emphasizes the derived relation. These related terms occur in database-constraint literature. See the definition of a violation query and its result tuples in [this database-diagnosis paper, Definition 2.3](https://citeseerx.ist.psu.edu/document?doi=2b9c427f3b701b8eda9c14f50f7ec815320f6d29&repid=rep1&type=pdf) and violation views in [Reflections on Data Integration for SDN](https://www.jasoncroft.info/docs/sdnnfv17.pdf).

Related concepts must remain distinct:

| Concept | Meaning in this evaluation |
| --- | --- |
| Discrepancy delta | Structured mismatch between required and actual shape or behavior; distinct from the edits needed to repair it |
| Violation relation | Established ways in which actual data or behavior breaches a requirement |
| Relational difference / anti-join | A way to find missing required tuples in a complete finite relation |
| Residual constraints / outstanding obligations | Requirements not yet established, which can include unknown rather than invalid information |
| Repair relation | Candidate changes that might satisfy requirements; separate from diagnosis |
| Schema difference | Comparison between two schemas, not necessarily validation of an instance against a schema |

For a report-shaped precedent, SHACL validation results associate a subject, path, value, source constraint, severity, and details. This is a terminology and report-design reference only; SHACL is not a fifth candidate. See [W3C validation results](https://www.w3.org/TR/shacl/#results-validation-result).

### Proposed query and result contract

The following is logical notation, **not implemented Ewe syntax**:

```text
obligation(snapshot, subject, requirement)
established(snapshot, subject, requirement, evidence)
violation(snapshot, subject, requirement, kind, witness)
unresolved(snapshot, subject, requirement, reason)
repair_candidate(snapshot, violation_id, proposal, preconditions)
```

For finite obligations, `required - established` gives outstanding obligations. It does **not** automatically give violations. Derive a missing-item violation only when the relevant actual relation is known complete and the check completed. Membership also needs a defined satisfaction predicate: a quantity or range requirement is not merely equality of row labels.

Illustrative cases:

| Requirement and actual information | Correct interpretation |
| --- | --- |
| A complete schema requires a bearing role; its roles list lacks one | Missing-role violation |
| A pump requires pressure rating >= 200 kPa; its concrete rating is 150 kPa | Value-conflict violation |
| An observed rating is `number & >=100000`, with no stronger evidence | Requirement not established; compatible refinement to >= 200 kPa is possible |
| A part has not been inspected | Unknown actual condition, not a missing part or a healthy part |
| A diagnostic query hits its work budget before finding a role | Incomplete evaluation, not proof of no role |
| A closed component shape rejects an extra authored field | Unexpected-field violation |
| A source event and measured trajectory contradict a declared behavior contract | Behavioral violation, with trace and operating-condition evidence |

Compatible refinement cannot repair a concrete contradiction: unifying 150 kPa with >= 200 kPa fails. A repair would propose a changed rating or different component under an explicit edit policy. There may be several repairs and no unique minimal structural delta. Do not promise a generic CUE schema-subtraction or automatic repair algorithm.

Proposed normalized result shape (illustrative JSON):

```json
{
  "snapshot_id": "anatomy-fixture-01",
  "contract_version": "evaluation-v1",
  "evaluation": {"status": "complete"},
  "findings": [{
    "id": "missing-bearing-role",
    "subject": "fixture_pump",
    "requirement": "pump.anatomy.bearing",
    "verdict": "violated",
    "kind": "missing_role",
    "severity": "error",
    "path": "latent_schema.roles",
    "expected": {"role_family": "bearing", "minimum_count": 1},
    "actual": {"count": 0},
    "evidence": ["schema:fixture_pump", "coverage:roles-complete"],
    "rule": "pump_requires_bearing"
  }]
}
```

The fixture requirement above is an authored test policy, not a universal law that every pump technology must contain the same bearing design. Bind obligations to declared component families and reviewed exceptions.

Use per-obligation verdicts `satisfied`, `violated`, or `unknown`. Separately report evaluation `complete`, `incomplete`, or `error`, including reason and budget. Known violations may survive an interrupted run. An empty findings list means conformance only when all applicable obligations were enumerated and satisfied, required inputs were complete, and evaluation completed. Errors and unsupported checks are never passes.

Preserve source references, snapshot identity, contract version, and evidence visibility. Include expectation and actual-value descriptions without concretizing unresolved CUE constraints. Suggested fixes are optional proposals; diagnostic code must not write to the catalog or simulator.

### How each candidate would express violations

| Candidate | Initial implementation strategy | Cost to measure |
| --- | --- | --- |
| CUE | Ordinary shape validation plus explicit structured reports for selected cross-record contracts; normalize native errors through an adapter | Whether stable rule IDs, witnesses, and multiple diagnostics require duplicated rules or brittle error-text parsing |
| Ewe | Derive obligations and supporting facts; use the host for complete-set anti-joins and report assembly | How much logic escapes into Go; whether proof graphs and retained CUE constraints compensate |
| Prolog | Explicit violation predicates, aggregate checks, and stratified absence checks over grounded, complete snapshots | Provenance code, completeness discipline, and mapping of incomplete CUE descriptions |
| Logtalk | Same predicates behind reusable checking/observation protocols, with shared test objects | Whether interface reuse reduces changes and duplication enough to justify the extra layer |

Do not add Ewe negation or a generic shape-difference primitive before measuring this host-assisted baseline. If a small extension becomes necessary, record the exact failing query, alternatives, semantics, and acceptance test before proposing it. Positive recursion can remain in the language while finite coverage comparison happens outside it.

## Contracts for emergent behavior

| Intended promise | Contract to make explicit | Required evidence |
| --- | --- | --- |
| Authored detail has purpose | Anatomy eligibility, required role families, supported inspection depth, and explicit terminal parts | Catalog checks and runtime capability comparison |
| Anatomy explains failure | Effective causes identify valid roles; generic fallback is intentional or reported | Profile/schema checks and seeded failure runs |
| Manufacturer differences matter | Quality/design biases reach the intended wear/hazard path | Parameter-consumption evidence and controlled multi-seed comparisons |
| Ratings matter | Authoring values reach the selected binding and affect the intended response | Existing consumption checks plus perturbation tests |
| Cross-domain coupling is physical | Declared source/destination, dimensions, sign conventions, and ownership of transfers | Structural checks and measured balances |
| Bindings remain well behaved | Finite state, valid bounds, sensible limiting behavior, specified lag, and time-step sensitivity | Runs across operating points, transitions, and smaller time steps |
| Decomposition preserves history | Stable identity and quality; no reroll; prior observations remain consistent | Inspection-order and save/restore comparisons |
| Failures and repairs compose | Effects applied once; restoration scoped to affected state; retries do not accumulate changes | Transition sequences and persistence/replay tests |
| Knowledge remains mediated | Player queries cannot use uninspected internals or unavailable ground truth | Distinct debug/player snapshots and leakage tests |

Maximal decomposition is not a success metric. Explicit terminal anatomy can be correct at the game's chosen resolution. Likewise, a hypothetical repair being compatible does not establish availability, permission, or completed execution.

Inspection's effect on future aggregate dynamics needs a deliberate contract. Existing anatomy code recomputes hazard information after resolution. Do not silently impose full observational invariance if refinement is intended to change that approximation. Always require no reroll and no contradiction of already established history; separately decide and test any permitted future-dynamics change.

Conservation checks must include external sources/sinks, stored energy, signed transfers, tolerances, and documented solver lag. A converter's one-tick coordination delay is not automatically a defect. Trace goldens detect change but do not establish physical correctness; balance and limiting-case checks supply independent evidence.

LLM-authored claims cannot certify themselves. Derive consumption and runtime-capability facts from the existing registries, factories, construction results, and measured execution. A newly added `supports_anatomy: true` flag is not sufficient evidence. Keep requirements and mutant expectations reviewable and separate from generated implementation content.

## Evaluation plan

### Phase 0: Freeze the comparison contract

Record exact repository revisions and dirty-input hashes, tool versions, enabled CUE experiments, OS/architecture, seeds, tolerances, and fixture hashes. Resolve supported CUE bridge availability without making it a prerequisite for every lane. Use an isolated CUE 0.18 binary/module setup rather than replacing the user's installed CLI.

Run the current Ewe milestone as baseline evidence. Assess CUE 0.18 compatibility in an isolated Ewe checkout/module; record any changes and rerun the existing constraint, defaults, equality, and entailment tests. Do not attribute 0.18 features to the unmodified 0.16.1 engine.

Freeze the initial obligation list, result format, valid fixtures, intentionally invalid fixtures, and expected unknown/incomplete outcomes before implementing the four versions. Label expected findings as policy, structural fact, numerical invariant, or statistical tendency.

Deliverable: a versioned fixture manifest, obligation inventory, and expected-results file. Exit criterion: every expected finding has a reviewed witness or a defined runtime experiment.

### Phase 1: Export one authoritative snapshot

Build a small adapter around Dewdrop's existing catalog loading, model resolution, and construction facilities. Do not independently reproduce override order or unit conversion in each language.

Export:

- Component/type/model IDs, schema roles, quantities, effective failure candidates, and source locations.
- Declared network relationships and generated bindings, with normalized units and provenance.
- Runtime-supported anatomy depth and active/reserved/unsupported behavior classifications.
- Relevant property-registry and rating-consumption evidence.
- Snapshot identity and explicit completeness per relation, including field presence distinct from unknown value.

Keep ordinary facts in a shared neutral representation. Preserve incomplete values as CUE expressions with their import/module context and hashes, rather than flattening them to null or silently selecting defaults. Report each candidate's translation cost. Allow Prolog/Logtalk to call the same CUE compatibility helper; count that integration rather than requiring a second CUE implementation.

Keep debug ground truth and player-visible observations in separate exports. Do not invoke inspection merely to answer a pre-inspection query.

Deliverable: a replayable snapshot and adapter parity checks against Dewdrop. Exit criterion: identical concrete facts and completeness declarations reach all four candidates, and incomplete descriptions round-trip without information loss.

### Phase 2: Anatomy authoring and violation audit

Use a small fixture derived from the real pump/motor catalog. Include the centrifugal-pump-to-electric-motor schema link and a coolant-pump failure mapping. Add synthetic invalid cases alongside the unchanged originals; do not describe those mutations as existing production bugs.

Implement the same questions in every candidate:

1. Which role types and nested schemas are reachable from this assembly?
2. Which declared decompositions are unsupported by the current runtime?
3. Which anatomy obligations are violated, satisfied, or unresolved?
4. Which roles can explain a named recorded failure after profile precedence?
5. What changes after a permitted inspection establishes the culprit?
6. Which incomplete component candidates remain compatible with a requirement, and what constraints remain?

Include duplicate role IDs, invalid quantities, nonexistent candidate roles, schema cycles, missing required roles, explicit terminal exceptions, and missing runtime support. Validate both unknown part condition and known absence. Treat a schema cycle according to a declared depth/termination policy rather than assuming every recursive description is invalid.

Deliverable: four implementations, normalized reports, and a side-by-side diagnostic comparison. Exit criterion: expected structural findings are identified with subject, requirement, and witness; valid exceptions remain valid; unknown state is not fabricated.

### Phase 3: Cross-domain relationships

Use the existing orbital thermal fixture. Ask which supporting components are shared by its pumping paths, and return the electrical/mechanical/fluid relationship chain. Add a controlled variant with independent power support and verify that the specific common-power finding disappears without claiming all redundancy risks are eliminated.

Use typed edge semantics: a shared zone, physical adjacency, and a necessary power dependency do not imply the same failure propagation. Treat reachability as potential impact unless a stronger behavioral contract supplies evidence.

Deliverable: dependency explanations and topology-variant comparisons. Exit criterion: conclusions follow declared edge meanings and identify common support without predicting unsupported numerical outcomes.

### Phase 4: Binding admission against the real simulator

Start with the existing converter cascade because it has explicit input/output coupling, losses, lag, and a trajectory fixture. Then repeat the exercise on one motor-pump or heat-exchanger coupling to measure reuse across domains.

The Go harness constructs and runs the actual bindings. Candidates generate/check test obligations, validate inputs, analyze traces or summaries, and produce reports. They do not replace those bindings with logical models.

| Experiment | Intended observation |
| --- | --- |
| Normal operation | Reach and sustain the expected operating regime; no non-finite state |
| Input loss and recovery | Output responds within the declared lag/storage contract |
| Explicit zero versus absent input | Defaults never turn a valid zero command into powered operation |
| Load or flow extremes | Defined behavior at no-load, near-zero flow, and rated boundaries |
| Energy or mass accounting | Residual lies within the documented tolerance and boundary model |
| Time-step variation | Compare dt and dt/2 over the same simulated duration; report model-specific discrepancy |
| Failure, repeated failure, repair | Effects and restoration follow declared ownership and idempotence |
| Snapshot and restore | Continuation agrees within specified deterministic/numeric tolerances |
| Unrelated component added | No unexplained change in the observed subsystem, subject to declared coupling |

Deliverable: commands, seeds, traces, summaries, diagnostics, and runtime overhead measurements. Exit criterion: the checks operate on production execution and distinguish expected lag, genuine defects, and unsupported assertions.

### Phase 5: Challenge the checks and measure authoring effort

Introduce isolated mutants: disconnect a consumed rating, remove a candidate mapping, keep converter output powered without a source, double-apply heat, reroll anatomy, and expose hidden evidence to a player query. Use disposable fixtures or isolated worktrees. For each mutant, record whether the relevant code path was exercised, then whether the defect was detected. An unexercised mutant is not a pass.

Retain legitimate controls, including explicit terminal parts, permitted incompleteness, documented lag, and intended default behavior. Compare findings to reviewed expected results, not just one checker to another. Use normal regression tests where two implementations disagree.

For LLM authoring, give the same bounded component task, context, model, and acceptance contract to each workflow. Record first-pass defects, repair iterations, edits outside the component, and whether feedback led to an actual fix or merely weakened an obligation. Keep semantic policy changes out of automatic repair.

Deliverable: mutation results, authoring transcripts/diffs, and a maintenance comparison on a second component family.

### Phase 6: Decide what to keep

Report observed outcomes against the following criteria. Set resource/time budgets before running each workload; do not invent performance scores in advance.

| Criterion | Measurement or decision rule |
| --- | --- |
| Correctness | Expected findings caught, false positives, wrong witnesses, and silently skipped checks |
| Uncertainty | No incomplete/unknown/error outcome reported as conformance |
| Actionability | Stable requirement ID, source location, expected/actual information, and enough evidence to fix the issue |
| Simplification | Domain rules duplicated, host glue required, files touched for a second family, and maintenance effort |
| Runtime cost | Wall time, peak memory where available, bounded-query behavior, and any simulation overhead |
| Authoring benefit | First-pass acceptance and repair effort under the controlled LLM task |
| Semantic preservation | Defaults, incomplete constraints, identity, and visibility survive the adapter |
| Portability | Reproducible setup and results on the development target; document backend/tool constraints |

Required acceptance: all seeded must-detect cases in scope produce the expected verdict and an adequate witness; no known invalid fixture passes; no incomplete run passes; no hidden-state leak; no unexplained false positive on reviewed valid controls. Every unsupported check must be explicit and counted as a capability gap, never a pass. A candidate with an unsupported mandatory check has not passed that acceptance gate. Report the exact corpus and limits rather than claiming general correctness.

Choose the smallest retained combination that earns its cost:

- **CUE only** if declarative contracts plus existing Go checks answer the useful questions economically.
- **CUE + Prolog** if recursive audits, violations, and generation eliminate meaningful Go traversal/report code.
- **CUE + Logtalk** if the same logic becomes materially easier to reuse and maintain behind interfaces.
- **CUE + Ewe** if constraint-preserving relational answers and native explanations outweigh its language maintenance and host-assisted coverage checks.

Retire or freeze Ewe if its advantage reduces to syntax over operations that CUE and a small Prolog/Go layer already express cleanly. Conversely, do not reject it merely because another language can theoretically implement the same semantics: compare complete working solutions and their maintenance cost.

## Scope and immediate next step

This document delivers the analysis and evaluation design only. It does not install tools, upgrade dependencies, add language primitives, modify Dewdrop, or claim completed comparative results.

The first implementation slice is Phase 0 plus the smallest Phase 1/2 fixture: one assembly, effective failure-role mappings, a complete and an incomplete snapshot, and structured violation results. Establish those semantics before broadening to the whole catalog or the binding-runtime experiments.
