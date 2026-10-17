@experiment(functions)
package audit

import (
    "math"
    "list"
    "encoding/json"
)

classify: func(ok: bool) -> string: [if ok {"satisfied"}, if !ok {"violated"}][0]

#Sample: {
    t: number
    phase: string
    failed: bool
    flow: number
    head: number
    speed: number
    vin: number
    hot: number
    cold: number
    hot_before: number
    cold_before: number
    hot_capacity: number
    cold_capacity: number
    hot_q: number
    cold_q: number
    q: number
    mcp: number
    delta_t: number
    energy_before: number
    energy_after: number
    ...
}
#Run: {
    id: string
    pair: string
    dt: number & >0
    nominal_head: number
    nominal_speed: number & >0
    samples: [...#Sample]
    ...
}
#Part: {id: string, type: string, ...}
#Role: {id: string, type: string, quantity: int, required: bool, ...}
#Outcome: {mechanism: string, failed_role: string, parts: [...#Part], ...}
#Model: {
    id: string
    type: string
    manufacturer: string
    quality_tier: string
    head: number
    flow_rate: number
    schema: string
    profile: string
    outcomes: [...#Outcome]
    ...
}
#ProfileEntry: {mechanism: string, roles: [...string], weight: number, hazard_modifier: number, ...}
input: {
    kind: "trace" | "author"
    if kind == "trace" {
        id: string
        runs: [...#Run]
    }
    if kind == "author" {
        models: [...#Model]
        schemas: [...{id: string, roles: [...#Role], ...}]
        profile: [...#ProfileEntry]
    }
    ...
}

#RunAudit: {
    r: #Run
    let R = r
    ordered: [for i, s in R.samples if i > 0 {s.t > R.samples[i-1].t}]
    validOrder: true & !list.Contains(ordered, false)
    observations: [for s in R.samples {
        ratio: list.Min([s.speed/R.nominal_speed, 1.2])
        expected: number
        if s.failed {expected: 0}
        if !s.failed {expected: 1.5*R.nominal_head*ratio*ratio}
        affinityError: math.Abs(s.head-expected)
        affinityLimit: list.Max([0.001, math.Abs(expected)*1e-6])
        balanceError: list.Max([math.Abs(s.hot_q+s.cold_q), math.Abs(s.q-s.cold_q), math.Abs(s.q+s.hot_q)])
        streamMax: list.Max([0, s.mcp*s.delta_t])
        hotEnergyError: math.Abs((s.hot-s.hot_before)*s.hot_capacity-s.hot_q*R.dt)
        coldEnergyError: math.Abs((s.cold-s.cold_before)*s.cold_capacity-s.cold_q*R.dt)
        t: s.t
        head: s.head
        q: s.q
        affinityOK: affinityError <= affinityLimit
        balanceOK: balanceError <= 1e-6
        streamOK: s.q >= -1e-6 && s.q <= streamMax+1e-6
        energyOK: hotEnergyError <= 1e-5 && coldEnergyError <= 1e-5
    }]
    phases: [for phase in ["active", "recovery", "restored"] {
        name: phase
        n: len([for s in R.samples if s.phase == phase {s}])
        good: len([for s in R.samples if s.phase == phase && s.flow > 1e-5 {s}])
    }]
    operatingBad: len([for p in phases if p.n > 0 && p.good == 0 {p}]) > 0
    operatingMissing: len([for p in phases if p.n == 0 {p}]) > 0
    active: [for s in R.samples if s.phase == "active" {math.Abs(s.flow)}]
    off: [for s in R.samples if s.phase == "off" && s.t >= 5.5 {math.Abs(s.flow)}]
    failed: [for s in R.samples if s.phase == "failed" {
        t: s.t, head: s.head, flow: s.flow
        ok: math.Abs(s.head) <= 0.001 && math.Abs(s.flow) <= 1e-9
    }]
    checks: [
        for ruleName, field in {pump_affinity: "affinityOK", heat_balance: "balanceOK", stream_limit: "streamOK", thermal_energy: "energyOK"} {
            subject: R.id
            rule: ruleName
            if len(R.samples) == 0 {verdict: "unknown", detail: "\(R.id): samples=0; need observations"}
            if len(R.samples) > 0 {
                let bad = [for o in observations if !o[field] {o}]
                verdict: classify(len(bad)==0)
                let maxima = {
                    affinityError: list.Max([for o in observations {o.affinityError}])
                    heatBalanceError: list.Max([for o in observations {o.balanceError}])
                    hotEnergyError: list.Max([for o in observations {o.hotEnergyError}])
                    coldEnergyError: list.Max([for o in observations {o.coldEnergyError}])
                    q: list.Max([for o in observations {o.q}])
                    streamMax: list.Max([for o in observations {o.streamMax}])
                }
                detail: "\(R.id): observed \(len(R.samples)) samples; observed maxima=\(json.Marshal(maxima)); failing witnesses=\(json.Marshal(bad)); tolerances affinity=max(0.001,abs(expected)*1e-6), balance=1e-6, stream=1e-6, energy=1e-5"
            }
        },
        {
            subject: R.id
            rule: "operating_response"
            if operatingBad {verdict: "violated"}
            if !operatingBad && operatingMissing {verdict: "unknown"}
            if !operatingBad && !operatingMissing {verdict: "satisfied"}
            detail: "\(R.id): per-phase counts \(json.Marshal(phases)); need flow>1e-5 in active,recovery,restored"
        },
        {
            subject: R.id
            rule: "off_response"
            if len(active)==0 || len(off)==0 {
                verdict: "unknown"
                detail: "\(R.id): active count=\(len(active)), late off count=\(len(off)); both required"
            }
            if len(active)>0 && len(off)>0 {
                let a = list.Max(active)
                let o = list.Max(off)
                verdict: classify(a>0 && o<=0.1*a)
                detail: "\(R.id): active max=\(a), late-off max=\(o), required positive active and off<=\(0.1*a)"
            }
        },
        {
            subject: R.id
            rule: "failure_response"
            if len(failed)==0 {verdict: "unknown"}
            if len(failed)>0 {verdict: classify(!list.Contains([for s in failed {s.ok}], false))}
            detail: "\(R.id): failed samples=\(json.Marshal(failed)); require abs(head)<=0.001 and abs(flow)<=1e-9"
        },
    ]
}
#PairAudit: {
    id: string
    runs: [...#Run]
    let G = runs
    validSize: true & (len(G)<=2)
    if len(G)==2 {
        validHead: true & (G[0].nominal_head == G[1].nominal_head)
    }
    report: {
        subject: id
        rule: "dt_agreement"
        if len(G)<2 {
            verdict: "unknown"
            detail: "\(id): run count=\(len(G)); require two runs"
        }
        if len(G)==2 {
            if len(G[0].samples)==0 || len(G[1].samples)==0 {
                verdict: "unknown"
                detail: "\(id): sample counts \(len(G[0].samples)),\(len(G[1].samples)); require final samples"
            }
            if len(G[0].samples)>0 && len(G[1].samples)>0 {
                let a = G[0].samples[len(G[0].samples)-1]
                let b = G[1].samples[len(G[1].samples)-1]
                let hot = math.Abs(a.hot-b.hot)
                let cold = math.Abs(a.cold-b.cold)
                let flow = math.Abs(a.flow-b.flow)
                let limit = list.Max([1e-8,0.02*list.Max([math.Abs(a.flow),math.Abs(b.flow)])])
                verdict: classify(G[0].dt!=G[1].dt && hot<=0.1 && cold<=0.1 && flow<=limit)
                detail: "\(id): dt=\(G[0].dt),\(G[1].dt) must differ; final hot error=\(hot), cold error=\(cold) (limit 0.1), flow error=\(flow) (limit \(limit))"
            }
        }
    }
}

roles: {
    stator: "stator"
    rotor: "rotor"
    bearing_front: "bearing"
    bearing_rear: "bearing"
    containment_shell: "housing"
    impeller: "impeller"
    pump_housing: "pressure_vessel"
    controller_board: "pcb"
}
causes: {
    pump_bearing_wear: ["bearing_front", "bearing_rear"]
    motor_burnout: ["stator"]
    seal_degradation: ["containment_shell"]
    impeller_erosion: ["impeller"]
    controller_failure: ["controller_board"]
}
modelSpecs: {
    trial_coolant_eco: {head: 30000, flow_rate: 0.0002}
    trial_coolant_boost: {head: 60000, flow_rate: 0.0004}
}
let sourceInput = input
if input.kind == "trace" {
    runAudits: [for run in input.runs {#RunAudit & {r: run}}]
    groups: {for r in input.runs {"\(r.pair)": [for s in input.runs if s.pair==r.pair {s}]}}
    pairAudits: [for pairID, g in groups {#PairAudit & {id: pairID, runs: g}}]
    report: checks: list.Concat([[for a in runAudits for c in a.checks {c}], [for p in pairAudits {p.report}]])
    let traceReport = report
    envelope: {
        input: sourceInput
        validity: {
            order: [for a in runAudits {a.validOrder}]
            pairs: [for p in pairAudits {
                size: p.validSize
                if len(p.runs)==2 {head: p.validHead}
            }]
        }
        report: traceReport
    }
}
if input.kind == "author" {
    modelAudits: [for id, spec in modelSpecs {
        matches: [for m in input.models if m.id==id {m}]
        contractOK: len(matches)==1 && !list.Contains([for m in matches {
            m.type=="coolant_pump" && m.manufacturer=="orbital_systems" && m.quality_tier=="standard" &&
            math.Abs(m.head-spec.head)<=1e-9 && math.Abs(m.flow_rate-spec.flow_rate)<=1e-9 &&
            m.schema=="trial_serviceable_pump" && m.profile=="trial_serviceable_failure"
        }], false)
        materialEvidence: [for m in matches {
            count: len(m.outcomes)
            mechanisms: [for mech, candidates in causes {
                found: [for o in m.outcomes if o.mechanism==mech {o}]
                outcomes: [for o in found {
                    culpritOK: list.Contains(candidates,o.failed_role)
                    partCount: len(o.parts)
                    roleCounts: [for role, typ in roles {
                        len([for p in o.parts if p.id==role && p.type==typ {p}])
                    }]
                    ok: culpritOK && partCount==8 && !list.Contains([for n in roleCounts {n==1}],false)
                }]
                ok: len(found)==1 && !list.Contains([for o in outcomes {o.ok}],false)
            }]
            ok: count==5 && !list.Contains([for x in mechanisms {x.ok}],false)
        }]
        materialOK: len(matches)==1 && !list.Contains([for e in materialEvidence {e.ok}],false)
        checks: [
            {subject: id, rule: "model_contract", verdict: classify(contractOK), detail: "\(id): observed=\(json.Marshal(matches)); require type coolant_pump, manufacturer orbital_systems, standard, head=\(spec.head), flow=\(spec.flow_rate), schema trial_serviceable_pump, profile trial_serviceable_failure"},
            {subject: id, rule: "materialization_contract", verdict: classify(materialOK), detail: "\(id): observed=\(json.Marshal(matches)); require one outcome per five mechanisms, eight exact role/type pairs and culprit in \(json.Marshal(causes))"},
        ]
    }]
    schemaMatches: [for s in input.schemas if s.id=="trial_serviceable_pump" {s}]
    anatomyOK: len(schemaMatches)==1 && !list.Contains([for s in schemaMatches {
        len(s.roles)==8 && !list.Contains([for role, typ in roles {
            len([for r in s.roles if r.id==role && r.type==typ && r.quantity==1 && r.required {r}])==1
        }], false)
    }], false)
    failureEvidence: [for mech, candidates in causes {
        found: [for e in input.profile if e.mechanism==mech {e}]
        entries: [for e in found {
            weightsOK: e.weight==1 && e.hazard_modifier==1
            count: len(e.roles)
            roleCounts: [for c in candidates {len([for r in e.roles if r==c {r}])}]
            ok: weightsOK && count==len(candidates) && !list.Contains([for n in roleCounts {n==1}],false)
        }]
        ok: len(found)==1 && !list.Contains([for e in entries {e.ok}],false)
    }]
    failureOK: len(input.profile)==5 && !list.Contains([for e in failureEvidence {e.ok}],false)
    report: checks: list.Concat([
        [for a in modelAudits for c in a.checks {c}],
        [
            {subject: "trial_serviceable_pump", rule: "anatomy_contract", verdict: classify(anatomyOK), detail: "trial_serviceable_pump: observed=\(json.Marshal(schemaMatches)); require quantity=1, required=true and exact roles \(json.Marshal(roles))"},
            {subject: "trial_serviceable_failure", rule: "failure_contract", verdict: classify(failureOK), detail: "trial_serviceable_failure: observed=\(json.Marshal(input.profile)); require weight=hazard_modifier=1 and exact mechanism roles \(json.Marshal(causes))"},
        ],
    ])
    let authorReport = report
    envelope: {input: sourceInput, report: authorReport}
}
