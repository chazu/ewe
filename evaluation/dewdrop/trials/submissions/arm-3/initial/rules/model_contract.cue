
good: [for m in models if m.type=="coolant_pump" && m.manufacturer=="orbital_systems" && m.quality_tier=="standard" && m.schema=="trial_serviceable_pump" && m.profile=="trial_serviceable_failure" && math.Abs(m.head-required_head)<=1e-9 && math.Abs(m.flow_rate-required_flow)<=1e-9 {m.id}]
ok: len(models)==1 && len(good)==1

if ok {verdict: "satisfied"}
if !ok {verdict: "violated"}

