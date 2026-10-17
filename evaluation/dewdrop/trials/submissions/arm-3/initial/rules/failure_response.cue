
failed: [for s in samples if s.phase=="failed" {s}]
bad: [for s in failed if math.Abs(s.head)>0.001 || math.Abs(s.flow)>1e-9 {s}]
if len(failed)==0 {verdict: "unknown"}
if len(failed)>0 && len(bad)>0 {verdict: "violated"}
if len(failed)>0 && len(bad)==0 {verdict: "satisfied"}

