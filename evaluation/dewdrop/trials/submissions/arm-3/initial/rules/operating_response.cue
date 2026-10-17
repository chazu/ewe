
phases: [for p in ["active","recovery","restored"] {
 present: [for s in samples if s.phase==p {s}]
 good: [for s in present if s.flow>1e-5 {s}]
}]
bad: [for p in phases if len(p.present)>0 && len(p.good)==0 {p}]
missing: [for p in phases if len(p.present)==0 {p}]
if len(bad)>0 {verdict: "violated"}
if len(bad)==0 && len(missing)>0 {verdict: "unknown"}
if len(bad)==0 && len(missing)==0 {verdict: "satisfied"}

