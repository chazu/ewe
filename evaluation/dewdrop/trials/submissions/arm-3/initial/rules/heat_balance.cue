
bad: [for s in samples if math.Abs(s.hot_q+s.cold_q)>1e-6 || math.Abs(s.q-s.cold_q)>1e-6 || math.Abs(s.q+s.hot_q)>1e-6 {s}]

if len(samples)==0 {verdict: "unknown"}
if len(samples)>0 {
 if len(bad)==0 {verdict: "satisfied"}
 if len(bad)>0 {verdict: "violated"}
}

