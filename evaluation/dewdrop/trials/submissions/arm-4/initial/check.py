#!/usr/bin/env python3
"""JSON transport and shape/finite-value validation; all audit policy is Logtalk."""
import json, math, os, subprocess, sys
from pathlib import Path
def reject(message): raise ValueError(message)
def finite(x):
    if isinstance(x,float) and not math.isfinite(x): reject("nonfinite number")
    if isinstance(x,dict):
        for v in x.values(): finite(v)
    if isinstance(x,list):
        for v in x: finite(v)
def obj(x):
    if not isinstance(x,dict): reject("expected object")
def arr(x):
    if not isinstance(x,list): reject("expected array")
def field(x,k,t):
    if k not in x: reject("missing field "+k)
    v=x[k]
    if t=="number":
        if type(v) not in (int,float): reject("expected number: "+k)
    elif t=="string":
        if not isinstance(v,str): reject("expected string: "+k)
    elif t=="bool":
        if type(v) is not bool: reject("expected boolean: "+k)
    return v
def validate(x):
    obj(x); finite(x); kind=field(x,"kind","string")
    if kind=="trace":
        field(x,"id","string"); arr(x.get("runs"))
        for r in x["runs"]:
            obj(r)
            for k in ["id","pair"]: field(r,k,"string")
            for k in ["dt","nominal_head","nominal_speed"]: field(r,k,"number")
            arr(r.get("samples"))
            for s in r["samples"]:
                obj(s); field(s,"phase","string"); field(s,"failed","bool")
                for k in ["cold","cold_before","cold_capacity","cold_q","delta_t","energy_after","energy_before","flow","head","hot","hot_before","hot_capacity","hot_q","mcp","q","speed","t","vin"]:
                    field(s,k,"number")
    elif kind=="author":
        for k in ["models","schemas","profile"]:
            if k in x:
                arr(x[k])
                for v in x[k]: obj(v)
    else: reject("unknown input kind")
def main():
    if len(sys.argv)!=2: reject("usage: check.py INPUT.json")
    source=Path(sys.argv[1]).resolve()
    x=json.loads(source.read_text(),parse_constant=lambda s: reject("nonfinite "+s))
    validate(x)
    here=Path(__file__).resolve().parent
    tools=json.loads((here.parent/"tools.json").read_text())
    (here.parent/"scratch").mkdir(exist_ok=True)
    env=dict(os.environ, LOGTALKHOME=str(Path(tools["logtalk_bootstrap"]).parent.parent), LOGTALKUSER=str(here.parent/".logtalk"))
    p=subprocess.run([tools["swipl"],"-q","-f",tools["logtalk_bootstrap"],"-s",str(here/"main.pl"),"--",str(source),str(here/"auditor.lgt")],capture_output=True,text=True,timeout=27,cwd=here.parent,env=env)
    if p.returncode:
        sys.stderr.write(p.stderr); reject("native auditor exited "+str(p.returncode))
    out=json.loads(p.stdout)
    sys.stdout.write(json.dumps(out,separators=(",",":"))+"\n")
if __name__=="__main__":
    try: main()
    except Exception as e:
        print(str(e),file=sys.stderr); sys.exit(1)
