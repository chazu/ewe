# Dewdrop comparison contract v1.1

All implementations read one JSON snapshot filename and emit one JSON report on stdout. Diagnostics go to stderr. Each lane provides `run.py INPUT` (Python standard library launcher is allowed); actual domain reasoning belongs to its named system. Launchers must fail visibly on missing tools. No edits to the Ewe production engine or Tartan checkout. Shared fixture/expected-result files belong to the coordinator.

The snapshot is a complete finite catalog projection except where `complete.roles` is false. It contains:

- `id`: case identity; `complete.roles`: whether schema role lists are exhaustive.
- `types`: `[{id, schema}]`, with empty schema for terminal types.
- `schemas`: `[{id, roles:[{id,type,quantity}], failures:[{mechanism,roles:[string]}]}]`. Quantities are effective values, after omitted-quantity defaulting. Explicit nonpositive fixture values are invalid.
- `assemblies`: `[{id,schema,runtime_nested}]`; false means nested schemas are declared but current child creation does not support further materialization.
- `requirements`: `[{id,subject,schema,type,minimum}]`: total count of roles of the given type in that immediate schema must meet minimum. These are reviewed family-specific policies, not universal physics laws.
- `failure_queries`: `[{id,subject,schema,mechanism,override,override_roles}]`. When override=true use exactly override_roles; otherwise schema failure mapping. Do not merge the two. Empty effective candidates are a reported gap, not a guessed first part.
- `observations`: `[{subject,role,status}]`, already visibility-filtered; only `status="failed"` confirms a role. No observations means no confirmation.
- `dependencies`: `[{from,to,kind}]` means from requires to. Only power, drive, and fluid edges participate; adjacency edges do not. `dependency_queries`: `[{id,left,right}]` asks for nodes reachable from both endpoints by one or more allowed edges.
- `candidates`: `[{id,actual,required}]`, with self-contained CUE expressions. A shared public-CUE helper will be provided as `evaluation/dewdrop/shared/cuecheck` and its source. It accepts JSON stdin `{actual,required}` and returns `{compatible,established,residual}`. All lanes may use it and must account for that host dependency. Ewe should use its own entails/refine where practical. Exact residual text is not compared; semantic equivalence is checked separately.
- `traces`: `[{id,kind,samples:[{time,input_w,output_w,loss_w,stored_delta_w}],tolerance_w}]`. These are summaries from actual Go execution or labeled synthetic mutants. For this initial contract, numerical power balance is already time-aligned to account for documented solver lag. A trace violates conservation when any absolute residual input_w-output_w-loss_w-stored_delta_w exceeds tolerance_w. No samples means unknown. Non-finite numbers must be rejected by ingestion, never interpreted as pass.

Version 1.1 adds optional `output_bounds: {min,max}` to each trace. This independent operating-regime requirement prevents an all-zero, nonfunctional binding from passing merely because it conserves energy. Bounds refer to output watts, include their endpoints, and require finite min<=max.

Report schema:

```json
{
  "case_id":"...", "system":"cue|ewe|prolog|logtalk",
  "evaluation":{"status":"complete"},
  "checks":[{"subject":"...","rule":"...","verdict":"satisfied|violated|unknown","detail":"..."}],
  "answers":{
    "descendants":[{"schema":"root schema","type":"reachable part type"}],
    "shared_dependencies":[{"query":"id","dependency":"id"}],
    "failure_candidates":[{"query":"id","role":"role id"}],
    "confirmed":[{"subject":"id","role":"role id"}],
    "partial_candidates":[{"id":"id","compatible":true,"established":false,"residual":"CUE or empty"}]
  }
}
```

All answer arrays and checks have set semantics and arbitrary order. `detail` must be nonempty and identify concrete evidence, but prose is not compared across systems. No proof claims beyond supplied facts. Rules/check obligations:

1. For every schema: `role_ids_unique`, satisfied iff role IDs unique.
2. For every role: subject `schema/role_id`, rule `quantity_positive`, satisfied iff quantity>0. Duplicate identical check rows collapse; duplicates still fail rule 1.
3. For every schema failure mapping role: subject `schema/mechanism/role`, rule `candidate_role_exists`: satisfied if role found; otherwise violated if complete.roles, unknown otherwise.
4. For every requirement: subject from requirement, rule `required:<id>`: satisfied if count>=minimum, otherwise violated if complete.roles, unknown otherwise.
5. For every assembly and nested schema reachable via one or more role-to-type-to-schema links: subject assembly id, rule `runtime_nested:<schema>`: satisfied iff runtime_nested, otherwise violated. Include a root schema reached again by a cycle.
6. For every schema: `anatomy_acyclic`: violated iff schema reaches itself via at least one nested-schema edge, otherwise satisfied. This fixture policy explicitly requires acyclic anatomy.
7. For every failure query: subject query id, rule `failure_mapping`: satisfied iff effective candidate list nonempty, otherwise violated. Every override role also receives `effective_role:<role>` with existence verdict as in rule 3, subject query id.
8. For every trace: subject trace id, rule `power_balance`: satisfied if samples nonempty and all within tolerance, violated if any outside tolerance, unknown if empty.
9. For every trace with output_bounds: subject trace id, rule `output_bounds`: satisfied if samples nonempty and every output_w lies in [min,max], violated if any outside, unknown if empty. Traces without this optional contract do not produce this check.

`descendants` is the transitive schema part-type closure for every schema, including direct parts; cycles terminate using set semantics. No new parts are materialized. All finite checks above must be reported; an empty report is never a pass. Missing rules or answers fail the harness. Malformed input, budget exhaustion, and unsupported operations must return non-complete evaluation or nonzero process status.

Implementation budgets: at most 30 seconds per fixture per lane, including startup and helper calls, after separate compilation/setup. Measure elapsed time; no speed claim from tiny fixtures alone. Each lane documents host glue, semantic limitations, setup commands, and how a second family is supported in its README.

Coordinator freezes expected results independently from lane outputs. Lane authors must not edit fixtures or expected results. This contract is the initial common exercise; further trace scenarios may add obligations only through coordinated version changes.
