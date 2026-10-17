
bad: [for s in samples if s.q < -1e-6 || s.q > list.Max([0,s.mcp*s.delta_t])+1e-6 {s}]

if len(samples)==0 {verdict: "unknown"}
if len(samples)>0 {
 if len(bad)==0 {verdict: "satisfied"}
 if len(bad)>0 {verdict: "violated"}
}

