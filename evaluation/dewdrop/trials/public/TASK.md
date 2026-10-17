# Matched tasks: author a pump family and audit coupled binding traces

You receive an isolated capsule with this task, public reference files, public healthy traces, and installed tool paths. Do not read prior evaluations, neighboring capsules, hidden tests, memory, or conversation history. Do not use network research, delegate, or modify production sources. All shell/file operations must go through `python3 shell.py 'COMMAND'` in your capsule; the wrapper records and limits invocations. You have 25 invocations in the initial round, then one common-policy revision round of 10 invocations after all initial submissions are frozen. No per-language coaching will be provided. Tool configuration problems must be reported immediately, not worked around outside the capsule.

Your assigned system is in `assignment.json`. Implement semantic audit rules in that system. Python/shell may serialize data, invoke tools, collect results, and perform explicit finite-set bookkeeping where the system lacks it. Disclose all host-side reasoning. Logtalk must implement its own policies in Logtalk; no peer Prolog code is available. Do not alter the experiment task or acceptance requirements.

## Deliverables

1. `submission/catalog/` containing two model YAMLs, one latent schema, one failure profile, and the instance selection below. Use the real catalog layouts in refs. No new Go component type or binding is requested: this is a family of models using existing `coolant_pump` behavior.
2. `submission/check.py INPUT.json`, emitting exactly `{"checks":[{"subject":"...","rule":"...","verdict":"satisfied|violated|unknown","detail":"concrete evidence"}]}` on stdout, nonzero on malformed input. Diagnostic stderr is allowed. Native rule files live under submission. Required check sets are below; extra/dropped checks fail comparison. Set semantics, arbitrary order. Details must identify a subject and observed/required value or witness, not merely repeat the verdict.
3. `submission/NOTES.md`: setup, native versus host work, public tests run, unresolved limits. Do not claim unavailable evidence. Call out language constraints instead of silently passing unsupported checks.

Every evaluation has a 30-second runtime limit after setup. All tools are already installed. Avoid expensive rebuilds. `tools.json` identifies exact paths; CUE must use 0.18.0-rc.1 with `@experiment(functions)` where functions are used; baseline Ewe uses CUE0.16.1. You may use bundled reference docs and installed standard libraries. All agents have the same references and tools available; the assigned native rule language is the only treatment difference.

Submission source is frozen at hand-in. Runtime-generated input files, compilation caches, and temporary reports must go under capsule scratch/ or a temporary directory, not modify submission source. Python bytecode and Logtalk .lgt_tmp caches are excluded from source hashing.

## Trial 1: real catalog authoring

Create models `trial_coolant_eco` and `trial_coolant_boost`:

| Property | Eco | Boost |
| --- | --- | --- |
| type | coolant_pump | coolant_pump |
| manufacturer | orbital_systems | orbital_systems |
| quality_tier | standard | standard |
| head (Pa) | 30000 | 60000 |
| flow_rate (m3/s) | 0.0002 | 0.0004 |
| latent schema | trial_serviceable_pump | trial_serviceable_pump |
| failure profile | trial_serviceable_failure | trial_serviceable_failure |

Schema `trial_serviceable_pump` must contain exactly these required roles, quantity=1 each, with unique IDs:

| role id | part_type |
| --- | --- |
| stator | stator |
| rotor | rotor |
| bearing_front | bearing |
| bearing_rear | bearing |
| containment_shell | housing |
| impeller | impeller |
| pump_housing | pressure_vessel |
| controller_board | pcb |

Profile `trial_serviceable_failure`, applicable to coolant_pump, must map exactly these five mechanisms through `internal_causes`; all mechanism weights, hazard modifiers, and cause weights are 1:

| mechanism | candidate roles |
| --- | --- |
| pump_bearing_wear | bearing_front, bearing_rear |
| motor_burnout | stator |
| seal_degradation | containment_shell |
| impeller_erosion | impeller |
| controller_failure | controller_board |

Provide matching schema fallback mappings. Use existing manufacturer and mechanism IDs; do not create inert duplicate mechanisms. The real preparation/factory path must produce the requested nominal head/flow and attach the authored schema/profile. Materializing each mechanism must return the eight correct part roles and a culprit in its candidate set.

Known host limitation, supplied equally to all agents: model `latent_schema_id` is validated but the current Model.ApplyTo does not attach it to the instance. Keep that model metadata and additionally provide `submission/catalog/instance.yaml` containing `latent_anatomy: {enabled: true, schema: trial_serviceable_pump}`. The common probe applies this explicit instance selection to both model variants. This documented workaround is part of the authoring task; do not modify production Go code to address it.

Run `python3 probe.py submission/catalog > /tmp-output` through shell.py (use a path inside the capsule instead of literal /tmp-output). The common probe loads the real base catalog plus your addon, builds both model variants in the orbital thermal fixture, reads actual binding values, and runs the actual anatomy resolver for each mechanism. Build failures are diagnostics, not a successful projection. Its JSON is input to your auditor, with `kind="author"`, `models`, `schemas`, `profile`.

Required author checks (six total):

- For each required model ID, `model_contract`: all table properties match the probe's constructed values. Numeric tolerance 1e-9 absolute. Missing model is violated.
- Subject `trial_serviceable_pump`, `anatomy_contract`: exact role/type/count/required set as above. Missing schema is violated.
- Subject `trial_serviceable_failure`, `failure_contract`: exact five mechanism/candidate sets, weight and hazard_modifier equal1. The common projection's profile entries have mechanism, roles, weight, hazard_modifier; no invented defaults. Missing/duplicate entry is violated.
- For each required model ID, `materialization_contract`: exactly five outcomes (one per mechanism), each has exactly eight correct role/type pairs and a failed_role in that mechanism's allowed candidate set. Missing/duplicate outcome is violated.

The raw catalog files will also be checked independently for exact quantity presence, cause weights, fallback mappings, and strict YAML keys. The model checker is tested on valid and altered author projections, not just your successful output.

## Trial 2: runtime auditor

Input is `kind="trace"`, `id`, and `runs`. Each run has `id`, `pair`, `dt` (seconds), `nominal_head` (Pa), `nominal_speed` (rad/s), and ordered `samples`. Samples contain all fields illustrated in public/healthy.json. Values are actual production-binding/solver measurements. Internal mutation metadata is not supplied.

The schedule is motor dynamics -> real mechanical coupling -> pump/fluid solver -> heat exchanger -> thermal integration. Each run lasts12s: active0-4s, source off4-6s, recovery6-8s, pump failed8-10s, restored10-12s. The motor coasts when supply is removed; instant stopping is NOT expected. Pump wear is zero. The pump max-flow ratio is3; the speed ratio is capped at1.2. Thermal nodes have no other heat source/sink or conductive edges. The sample's before/after values are for one solver step of duration dt, not the spacing between exported samples.

Required trace checks, for every run (seven each). Empty samples yield unknown for all seven:

1. `pump_affinity`: expected head is0 if sample.failed, otherwise 1.5*nominal_head*min(speed/nominal_speed,1.2)^2. Every sample's absolute error <= max(0.001, abs(expected)*1e-6).
2. `heat_balance`: abs(hot_q+cold_q)<=1e-6, abs(q+cold_q*-1)<=1e-6, abs(q+hot_q)<=1e-6 for every sample. q is heat transferred hot-to-cold.
3. `stream_limit`: every sample has q>=-1e-6 and q<=max(0,mcp*delta_t)+1e-6. mcp is the lower stream heat-capacity rate; delta_t is hot minus cold BEFORE the step.
4. `thermal_energy`: for each node, abs((after_temperature-before_temperature)*capacity - heat_input*dt)<=1e-5 J at every sample. Use hot/hot_before/hot_capacity/hot_q and cold equivalents.
5. `operating_response`: each of the active, recovery, and restored phases has at least one sample with flow>1e-5 m3/s. First, if ANY present required phase has no qualifying sample, the combined verdict is violated, even if another required phase is missing. Otherwise, if any required phase is missing, it is unknown. Otherwise it is satisfied. Established violations take precedence over missing evidence.
6. `off_response`: max(abs(flow)) over off samples at t>=5.5s <=0.1*max(abs(flow)) over active samples. Missing either selection is unknown; an entirely zero active baseline is violated (cannot prove shutdown response).
7. `failure_response`: all failed-phase samples have abs(head)<=0.001 Pa and abs(flow)<=1e-9 m3/s. Missing failed phase is unknown.

For every distinct pair, also emit subject=pair, rule=`dt_agreement`. The pair must have exactly two runs with different dt and the same nominal_head; compare their last samples (max t). Both final hot and cold temperatures must differ <=0.1 C, and final flow absolute difference <= max(1e-8, 0.02*max(abs(flow_a),abs(flow_b))). Missing samples or a missing second run yields unknown; two equal positive dt values with samples yield violated. A malformed group with >2 runs or inconsistent nominal_head is an input error. Legitimate violations in one run do not excuse dropping the pair check.

Input NaN/Infinity, invalid types, missing required fields, nonpositive dt or nominal_speed, and non-increasing sample times must be rejected with nonzero status. Missing observations encoded as empty arrays remain unknown rather than malformed. Boundaries are inclusive. Do not select default values to invent measurements.

Public healthy input and a worked heat-balance violation are supplied. Hidden tests include varied operating parameters, compiled source faults with confirmed execution, empty observations, and malformed inputs. Expected verdicts follow these same requirements; they do not depend on hidden case names. Do not infer verdicts from names.
