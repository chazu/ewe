
computed: [for s in samples {
 ratio: list.Min([s.speed/nominal_speed,1.2])
 expected: number
 if s.failed {expected: 0}
 if !s.failed {expected: 1.5*nominal_head*ratio*ratio}
 error: math.Abs(s.head-expected)
 tolerance: list.Max([0.001,math.Abs(expected)*1e-6])
}]
bad: [for s in computed if s.error>s.tolerance {s}]

if len(samples)==0 {verdict: "unknown"}
if len(samples)>0 {
 if len(bad)==0 {verdict: "satisfied"}
 if len(bad)>0 {verdict: "violated"}
}

