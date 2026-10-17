
bad: [for s in samples if math.Abs((s.hot-s.hot_before)*s.hot_capacity-s.hot_q*dt)>1e-5 || math.Abs((s.cold-s.cold_before)*s.cold_capacity-s.cold_q*dt)>1e-5 {s}]

if len(samples)==0 {verdict: "unknown"}
if len(samples)>0 {
 if len(bad)==0 {verdict: "satisfied"}
 if len(bad)>0 {verdict: "violated"}
}

