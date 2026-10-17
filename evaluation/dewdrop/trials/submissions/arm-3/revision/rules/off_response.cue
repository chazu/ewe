
active: [for s in samples if s.phase=="active" {math.Abs(s.flow)}]
off: [for s in samples if s.phase=="off" && s.t>=5.5 {math.Abs(s.flow)}]
if len(active)==0 || len(off)==0 {verdict: "unknown"}
if len(active)>0 && len(off)>0 {
 baseline: list.Max(active)
 coast: list.Max(off)
 if baseline==0 || coast>0.1*baseline {verdict: "violated"}
 if baseline>0 && coast<=0.1*baseline {verdict: "satisfied"}
}

