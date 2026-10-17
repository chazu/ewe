#!/usr/bin/env python3
"""JSON transport only. All audit policy and structural checks run in Prolog."""
import json, math, subprocess, sys
from pathlib import Path
def finite(v):
    if isinstance(v,float) and not math.isfinite(v): raise ValueError("nonfinite number")
    if isinstance(v,list):
        for x in v: finite(x)
    if isinstance(v,dict):
        for x in v.values(): finite(x)
def unique_pairs(pairs):
    d={}
    for k,v in pairs:
        if k in d: raise ValueError("duplicate JSON key: "+k)
        d[k]=v
    return d
try:
    if len(sys.argv)!=2: raise ValueError("usage: check.py INPUT.json")
    data=json.loads(Path(sys.argv[1]).read_text(), object_pairs_hook=unique_pairs)
    finite(data)
    root=Path(__file__).resolve().parent
    tools=json.loads((root.parent/"tools.json").read_text())
    p=subprocess.run([tools["swipl"],"-q","-f","none","-s",str(root/"main.pl")],input=json.dumps(data,allow_nan=False),text=True,capture_output=True,timeout=28)
    sys.stdout.write(p.stdout);sys.stderr.write(p.stderr)
    sys.exit(p.returncode)
except Exception as e:
    print(str(e),file=sys.stderr);sys.exit(1)
