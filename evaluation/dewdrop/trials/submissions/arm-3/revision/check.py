#!/usr/bin/env python3
"""JSON transport, input validation, finite grouping; policies execute in Ewe."""
import json, math, subprocess, sys, tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent
CAPSULE=ROOT.parent
FIELDS={
 "pump_affinity":"t speed head failed",
 "heat_balance":"t hot_q cold_q q",
 "stream_limit":"t q mcp delta_t",
 "thermal_energy":"t hot hot_before hot_capacity hot_q cold cold_before cold_capacity cold_q",
 "operating_response":"t phase flow",
 "off_response":"t phase flow",
 "failure_response":"t phase head flow",
}
REQUIREMENTS={
 "pump_affinity":"head = failed ? 0 : 1.5*nominal_head*min(speed/nominal_speed,1.2)^2; abs error <= max(0.001,abs(expected)*1e-6)",
 "heat_balance":"abs(hot_q+cold_q), abs(q-cold_q), abs(q+hot_q) <= 1e-6",
 "stream_limit":"-1e-6 <= q <= max(0,mcp*delta_t)+1e-6",
 "thermal_energy":"abs((after-before)*capacity-heat_input*dt) <= 1e-5 for each node",
 "operating_response":"each active/recovery/restored phase has flow > 1e-5; observed violations precede missing phases",
 "off_response":"late off max abs flow <= 0.1*active max abs flow; nonzero active baseline required",
 "failure_response":"failed phase abs(head)<=0.001 and abs(flow)<=1e-9",
 "dt_agreement":"two different positive dt; final hot/cold difference <=0.1 and flow difference<=max(1e-8,0.02*max(abs(final flows)))",
 "model_contract":"one model: coolant_pump, orbital_systems, standard, trial_serviceable_pump, trial_serviceable_failure; head/flow within 1e-9 of required values",
 "anatomy_contract":"exactly eight required single-count roles and types in native expected_roles",
 "failure_contract":"exactly five mechanisms with native expected_causes; weight=hazard_modifier=1",
 "materialization_contract":"exactly five mechanism outcomes with eight exact role/type pairs and allowed failed role",
}
def fail(message): raise ValueError(message)
def obj(x,where):
 if type(x) is not dict: fail(where+" must be an object")
def arr(x,where):
 if type(x) is not list: fail(where+" must be an array")
def string(x,where):
 if type(x) is not str: fail(where+" must be a string")
def number(x,where):
 if type(x) not in (int,float) or not math.isfinite(x): fail(where+" must be a finite number")
def fields(x,names,kind,where):
 for n in names.split():
  if n not in x: fail(where+" missing "+n)
  kind(x[n],where+"."+n)
def finite(x):
 if type(x) is float and not math.isfinite(x): fail("non-finite input")
 if type(x) is list:
  for v in x: finite(v)
 if type(x) is dict:
  for v in x.values(): finite(v)
def validate(data):
 obj(data,"input");finite(data)
 if data.get("kind")=="trace":
  fields(data,"id",string,"input"); fields(data,"runs",arr,"input")
  ids=set();groups={}
  for r in data["runs"]:
   obj(r,"run");fields(r,"id pair",string,"run");fields(r,"dt nominal_head nominal_speed",number,r["id"]);fields(r,"samples",arr,r["id"])
   if r["id"] in ids: fail("duplicate run id")
   ids.add(r["id"])
   if r["dt"]<=0 or r["nominal_speed"]<=0: fail("dt and nominal_speed must be positive")
   last=None
   for s in r["samples"]:
    obj(s,"sample"); fields(s,"t speed head flow hot cold hot_before cold_before hot_capacity cold_capacity hot_q cold_q q mcp delta_t energy_before energy_after vin",number,"sample")
    fields(s,"phase",string,"sample")
    if "failed" not in s or type(s["failed"]) is not bool: fail("failed must be boolean")
    if last is not None and s["t"]<=last: fail("non-increasing sample times")
    last=s["t"]
   groups.setdefault(r["pair"],[]).append(r)
  for pair,rs in groups.items():
   if len(rs)>2 or any(r["nominal_head"]!=rs[0]["nominal_head"] for r in rs): fail("malformed pair "+pair)
  return groups
 if data.get("kind")!="author": fail("kind must be trace or author")
 for k in ("models","schemas","profile"):
  if k in data: arr(data[k],k)
 for m in data.get("models",[]):
  obj(m,"model");fields(m,"id type manufacturer quality_tier schema profile",string,"model");fields(m,"head flow_rate",number,"model");fields(m,"outcomes",arr,"model")
  for o in m["outcomes"]:
   obj(o,"outcome");fields(o,"mechanism failed_role",string,"outcome");fields(o,"parts",arr,"outcome")
   for p in o["parts"]: obj(p,"part");fields(p,"id type",string,"part")
 for s in data.get("schemas",[]):
  obj(s,"schema");fields(s,"id",string,"schema");fields(s,"roles",arr,"schema")
  for r in s["roles"]:
   obj(r,"role");fields(r,"id type",string,"role");fields(r,"quantity",number,"role")
   if "required" not in r or type(r["required"]) is not bool: fail("required must be boolean")
 for p in data.get("profile",[]):
  obj(p,"profile entry");fields(p,"mechanism",string,"profile");fields(p,"weight hazard_modifier",number,"profile");fields(p,"roles",arr,"profile")
  for r in p["roles"]: string(r,"candidate role")
 return {}
def main():
 if len(sys.argv)!=2: fail("usage: check.py INPUT.json")
 data=json.loads(Path(sys.argv[1]).read_text(),parse_constant=lambda x:fail("non-finite JSON: "+x))
 groups=validate(data); jobs=[]
 def add(subject,rule,observed): jobs.append((subject,rule,observed))
 if data["kind"]=="trace":
  for r in data["runs"]:
   for rule,columns in FIELDS.items():
    observed={"samples":[{k:s[k] for k in columns.split()} for s in r["samples"]]}
    if rule=="pump_affinity": observed.update(nominal_head=r["nominal_head"],nominal_speed=r["nominal_speed"])
    if rule=="thermal_energy": observed["dt"]=r["dt"]
    add(r["id"],rule,observed)
  for pair,rs in groups.items():
   add(pair,"dt_agreement",{"runs":[dict(id=r["id"],dt=r["dt"],samples=[{k:s[k] for k in ("hot","cold","flow","t")} for s in r["samples"][-1:]]) for r in rs]})
 else:
  for id,head,flow in [("trial_coolant_eco",30000,0.0002),("trial_coolant_boost",60000,0.0004)]:
   ms=[m for m in data.get("models",[]) if m["id"]==id]
   add(id,"model_contract",dict(models=[{k:v for k,v in m.items() if k!="outcomes"} for m in ms],required_head=head,required_flow=flow))
   add(id,"materialization_contract",dict(models=[dict(outcomes=m["outcomes"]) for m in ms]))
  add("trial_serviceable_pump","anatomy_contract",dict(schemas=[s for s in data.get("schemas",[]) if s["id"]=="trial_serviceable_pump"]))
  add("trial_serviceable_failure","failure_contract",dict(profile=data.get("profile",[])))
 facts=[]
 for i,(subject,rule,observed) in enumerate(jobs):
  body="\n".join(k+": "+json.dumps(v,allow_nan=False) for k,v in observed.items())
  policy=(ROOT/"rules"/(rule+".cue")).read_text()
  facts.append("observation("+json.dumps(str(i))+", cue {\n"+body+"\n"+policy+"\n})")
 source=(ROOT/"auditor.ewe").read_text().replace("// FACTS","\n".join(facts))
 tools=json.loads((CAPSULE/"tools.json").read_text())
 with tempfile.TemporaryDirectory(prefix="audit-",dir=CAPSULE/"scratch") as tmp:
  path=Path(tmp)/"input.ewe";path.write_text(source)
  p=subprocess.run([tools["ewe"],"run","--json",str(path)],capture_output=True,text=True,timeout=28)
  if p.returncode: fail("Ewe evaluation failed: "+p.stderr+" "+p.stdout[:500])
  results=[json.loads(line)["result"] for line in p.stdout.splitlines() if line.strip()]
  if len(results)!=1 or results[0]["search"]!="complete": fail("incomplete Ewe evidence")
  verdicts={}
  for answer in results[0]["answers"]:
   b=answer["bindings"]; key=json.loads(b["id"]);verdict=json.loads(b["verdict"])
   if key in verdicts: fail("ambiguous native classification")
   verdicts[key]=verdict
  if set(verdicts)!=set(map(str,range(len(jobs)))): fail("native rules did not classify every required check")
 checks=[]
 for i,(subject,rule,observed) in enumerate(jobs):
  checks.append(dict(subject=subject,rule=rule,verdict=verdicts[str(i)],detail=subject+" requires "+REQUIREMENTS[rule]+"; observed "+json.dumps(observed,separators=(",",":"))))
 print(json.dumps({"checks":checks},allow_nan=False))
if __name__=="__main__":
 try: main()
 except Exception as e: print(str(e),file=sys.stderr);sys.exit(1)
