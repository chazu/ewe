# The Catalog Contract: How Parameters Flow (and How We Keep Them Honest)

**Audience:** anyone adding component types, simulation models, bindings, or
registry entries to dewdrop. Read this before wiring a new component; the
validation layers described here will fail your PR if the contract is broken,
and this doc explains what each failure means and what the correct fix is.

**Prime directive:** the catalog is the single source of truth for hardware
behavior. Dewdrop's emergent-gameplay promise depends on it — different
hardware must behave differently *because the catalog says so*, not because a
hardcoded default happens to differ. Every class of bug this document guards
against is some flavor of "the catalog said X and the simulation silently did
Y instead."

---

## 1. The parameter flow

A value declared in catalog YAML reaches physics through this chain:

```
catalog/simulation_models/<model>.yaml   rating: / initial_state:
        │  ResolveModels merges model → ComponentSpec
        ▼
catalog/component_types/<type>.yaml      bindings: {type, defaults} / networks: roles
        │  TopologyGeneratorV3 (simbuilder/topology_generator.go)
        │    - classification: declared networks: roles, then name heuristics
        │    - apply*Defaults: rating keys → *BindingSpec fields
        ▼
catalog.BindingsSpec (ElectricalBindingSpec, ThermalBindingSpec, …)
        │  netbuild factory switches (binding_factory.go, fluid.go)
        │    - spec fields → binding constructor configs
        ▼
simulation bindings (MotorElectricalBinding, RadiatorThermalBinding, …)

   … and in parallel, for state:

model initial_state + rating keys ──merged──▶ registry init
        │  netbuild addComponents → InitTypedState → property registry
        ▼
Component.TypedState (per-type state struct; property_registrations.go)
```

Four hand-offs, each of which can silently drop a value if the two sides
disagree about names or fields. Every hand-off now has a validator watching
it (section 3).

## 2. Authoring rules

These are the rules the validators enforce. They exist because each one was
violated in shipped code and produced a real, silent physics bug.

### 2.1 No zero-as-unset sentinels in constructors

```go
// WRONG — an explicit 0 becomes impossible to express:
if cfg.BiasStability == 0 {
    cfg.BiasStability = 1.0
}
```

Constructors take config values **literally**. Defaults belong at the
catalog/spec boundary, where "absent" and "zero" are distinguishable:

- binding declaration `defaults:` maps in the component type YAML,
- `apply*Defaults` fallbacks in the topology generator
  (`ratings.GetFloat("key", <default>)`),
- registry `InitHook`s keyed on **key absence** from the initial-state map
  (see the motor speed_setpoint hook in `property_registrations.go`).

Why: the sentinel produced the motor setpoint-0 bug (commanded OFF became
full speed, tartan-fdsp), the IMU bias bug (a test's perfect gyro silently
became 1 deg/hr, tartan-odwd), and ~15 constructor fields where a catalog
value could never express zero. Enforced by
`simulation/sentinel_lint_test.go`; the pre-existing sites (231 at lint
introduction, shrinking since) are frozen in `sentinel_ledger_test.go` and
should shrink, not grow.

### 2.2 Every stateful component type must be registered

If a component's type string is not in a `StateRegistration.ComponentTypes`
list (`property_registrations.go`), its `initial_state` is dropped, pre-tick
sensor reads see nil state, and actuator commands vanish until a binding
lazily creates zeroed state at first tick (tartan-exhl). Registration is ONE
line — add the type string to the right registration's list.

Enforced by: `simbuilder/registry_coverage_test.go` (catalog sweep),
`validateBindingStateCoverage` (binding-driven), `validateInitialStateCoverage`
(hard error), and the `component.EnsureTypedState` runtime warning.

### 2.3 initial_state keys must be consumable

A key in an `initial_state:` block must be an `Init:true` property of the
type's registration (or the Tier-1 `speed` special case). Anything else is a
**validation error** — the build fails. Runtime outputs (signal_strength,
drift_accumulated, attitude_error, …) do not belong in initial_state; if you
need a new initializable property, add an Init property to the registration.

### 2.4 Rating keys must be consumed by a rule (or ledgered)

Every `rating:` key on a model must be read by a topology rule, a scaling
function, or the registry init merge. `TypedRatings` tracks consumption
during topology generation; unread keys surface as `rating_coverage`
warnings at build time and fail `simbuilder/rating_coverage_test.go` in CI
unless ledgered in `ratingKeyAllowlist` (`simbuilder/rating_coverage.go`)
with a reason. Exact key names matter — `ua_coefficient_w_k` vs
`ua_coefficient` was a live 10× heat-exchanger error (tartan-ge8d).

IR detector geometry follows the same contract. The component types
`gimbaled_ir_sensor`, `ir_thermopile`, and `ir_quadrant_array` require
`rating.aperture_m2` and `rating.sensitivity_w_m2`. The registry init merge
places these values in the detector's init-only typed state; the joined-vessel
startup path then publishes them as the supergalactic detector profile. The
catalog compatibility validator enforces detector-specific area bounds and
checks extreme sensitivity claims against linked cooler setpoint and
bandwidth. These are startup/build checks and add no recurring tick work.

### 2.5 New binding types declare their contract in the manifest

`netbuild/binding_manifest.go` declares, per binding type, which spec fields
the factory consumes and which generator case produces them.
`binding_manifest_test.go` AST-extracts the factory's actual reads and fails
on any disagreement. If you add a factory branch or a new spec-field read,
you must update the manifest — and if your `ProducedBy` says "NOBODY", you
have documented debt, not a working feature (that state is exactly how
electrolyzers ran as 10 W heaters, tartan-2gzm).

### 2.6 Component types declare `bindings:` and `networks:` — and they are live

- `bindings: {electrical|thermal|fluid: {type, required, defaults}}` selects
  the factory branch. Without it, a name heuristic guesses, warns, and
  usually lands on a generic resistive load — which is how dedicated
  factory branches become unreachable.
- The **electrical** name heuristic has been fully retired: the
  `heuristicBindingAllowlist` (`simbuilder/heuristic_allowlist.go`) is empty,
  and `TestHeuristicCoverage_Simulations` fails if any component type in the
  real catalog reaches the heuristic (tartan-gq46). New types must declare
  `bindings.electrical` explicitly. The runtime still warns rather than
  errors so in-progress fixtures aren't blocked, but the coverage test now
  enforces emptiness. Thermal/fluid heuristics remain warnings
  (near-universal and benign).
- `networks:` role declarations (source/load/converter, pump/valve, …) are
  consulted by classification since tartan-bif3 (`getV3Extension` was a nil
  stub before — the blocks were documentation that lied). The `converter`
  electrical role now builds a two-edge, energy-conserving converter
  (tartan-9rh2.5): the `provides_bus` output-source edge routes to the
  dc_dc_converter/rectifier binding (EMF gated by the solved input-bus
  voltage), and the `on_bus` load edge to `converter_input_load` (draws the
  reflected P_out/η). The heuristic ledger (`heuristicBindingAllowlist`) is
  now empty — the electrical name heuristic is fully retired.
- A V3 load listed under a load-shed controller's `managed_loads` receives a
  generated series switch and private terminal before its ordinary load edge.
  The switch ID defaults to `<component>_breaker`; use `breaker_edge` only to
  select a different generated ID. The controller changes that switch, while
  the component's electrical binding remains attached to
  `<component>_load`.

### 2.7 Ledgers are debt registers, not escape hatches

Four ledgers exist: `statelessComponentTypes` (registry coverage),
`ratingKeyAllowlist` (rating coverage), `zeroSentinelLedger` (constructor
sentinels), and the manifest's `ProducedBy: "NOBODY"` entries. The rules:

1. every entry carries a reason and, where applicable, a tracking issue;
2. entries are **removed** when the underlying gap is fixed (stale entries
   fail their tests);
3. adding an entry to silence a check without a reason is never acceptable.

### 2.8 Fresh replacement and historical rebinding are distinct

Fresh physical cryocooler replacements reuse the binding's resolved construction
state, including runtime initial values and per-installation overrides. Ordinary
state rebinding preserves historical state. See the [replacement initialization
contract](design/cryocooler-replacement-initialization.md) before changing either
lifecycle path.

## 3. The validation layers (what fails, where, and what it means)

| Layer | Where it runs | Severity | It fired — what it means |
|---|---|---|---|
| Registry coverage sweep | `registry_coverage_test.go` (CI) | test failure | A catalog model/sim uses a type with no state registration. Register it or declare it stateless with a reason. |
| Binding-state coverage | `validateBindingStateCoverage`, build + validate | warning (`-strict` errors) | A component routed to a TypedState-creating binding has no registration. Same fix. |
| initial_state coverage | `validateInitialStateCoverage`, build + validate + simtest | **error** | Unregistered type with initial_state, or a key with no Init property. Fix the key/registration; don't ship the sim. |
| Target property coverage | `validateTargetPropertyCoverage`, build + validate | warning | Sensor/actuator targets a property outside the target type's Resolve/Apply set — it will read not-found / drop commands. Typo, or missing registry property. |
| Rating consumption | build warnings + `rating_coverage_test.go` (CI) | warning / test failure | A rating key is dead config. Fix the producer/consumer pair or ledger it. |
| Rating agreement | `rating_agreement_test.go` (CI) | test failure | Validator and generated runtime values disagree for a mapped capacity, voltage, power, or explicit thermal mass. Check alias precedence, units, and binding defaults; see [the design and implementation](design/catalog-rating-agreement.md). |
| Canonical rating reads | `rating_reads_lint_test.go` (CI) | test failure | A production `TypedRatings` read bypasses the resolver that owns its alias. Use the named resolver; physical exceptions need a local key, ticket, and reason and must remain in use. See [safeguard scope and implementation](design/catalog-rating-agreement.md#canonical-read-lint-and-migration). |
| Binding manifest | `binding_manifest_test.go` (CI) | test failure | Factory reads and manifest disagree. Update the manifest and check the produces side. |
| Sentinel lint | `sentinel_lint_test.go` (CI) | test failure | New `if x == 0 { x = default }` in a constructor. Move the default upstream. |
| Lazy-init tripwire | `component.EnsureTypedState`, tick time | log warning (once per type) | TypedState created lazily for an unregistered type — a gap every other layer missed, or a component built outside PrepareSimulation. |

Escalation ratchet: new checks generally land as warnings, the shipped
catalog is scrubbed, then the check escalates to an error/test failure. When
you fix a ledgered gap, delete the ledger entry in the same PR.

## 4. Where things live

| Concern | File |
|---|---|
| Property registry (single source of truth for typed state) | `internal/dewdrop/component/property_registrations.go` |
| Lazy-init helper + tripwire | `internal/dewdrop/component/ensure_typed_state.go` |
| Topology generation + rating consumption | `internal/dewdrop/simbuilder/topology_generator.go` |
| Rating ledger + dead-config warnings | `internal/dewdrop/simbuilder/rating_coverage.go` |
| Validator/runtime value agreement | `internal/dewdrop/simbuilder/rating_agreement_test.go` |
| Config validation (initial_state, binding-state, target-property) | `internal/dewdrop/simbuilder/config_validation.go`, `binding_state_coverage.go` |
| Binding parameter manifest | `internal/dewdrop/netbuild/binding_manifest.go` |
| Factory switches | `internal/dewdrop/netbuild/binding_factory.go`, `fluid.go` |
| Sentinel lint + frozen ledger | `internal/dewdrop/simulation/sentinel_lint_test.go`, `sentinel_ledger_test.go` |

## 5. Checklist: adding a new component type end-to-end

1. Component type YAML with `bindings:` declaration (never rely on the name
   heuristic) and accurate `networks:` roles.
2. State struct + `RegisterState` entry (or add the type string to an
   existing registration). `dd:` tags generate properties; hand-write
   aliases/hooks as needed.
3. If a new binding kind: factory branch + manifest entry + topology
   generator case mapping the rating keys, plus a unit test on the
   generator case (see `TestApplyElectricalLoadDefaults_IMU`).
4. Model YAML: `rating:` keys that your generator case reads (exact names);
   `initial_state:` keys that are Init properties only.
5. Run `dewdrop validate -catalog catalog/ <sim>.yaml` and
   `go test ./internal/dewdrop/simbuilder/ ./internal/dewdrop/netbuild/ ./internal/dewdrop/component/`
   — the layers above will tell you what you missed.
