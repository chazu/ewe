
empty: [for r in runs if len(r.samples)==0 {r.id}]
if len(runs)<2 || len(empty)>0 {verdict: "unknown"}
if len(runs)==2 && len(empty)==0 {
 a: runs[0].samples[len(runs[0].samples)-1]
 b: runs[1].samples[len(runs[1].samples)-1]
 ok: runs[0].dt!=runs[1].dt && math.Abs(a.hot-b.hot)<=0.1 && math.Abs(a.cold-b.cold)<=0.1 && math.Abs(a.flow-b.flow)<=list.Max([1e-8,0.02*list.Max([math.Abs(a.flow),math.Abs(b.flow)])])
 if ok {verdict: "satisfied"}
 if !ok {verdict: "violated"}
}

