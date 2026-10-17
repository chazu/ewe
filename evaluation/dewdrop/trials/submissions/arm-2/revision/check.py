#!/usr/bin/env python3
"""JSON transport only; all domain validation and verdicts execute in CUE."""
import json, math, pathlib, subprocess, sys, tempfile
ROOT = pathlib.Path(__file__).resolve().parent
def constant(s):
    raise ValueError("nonfinite JSON number: " + s)
def unique_object(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise ValueError("duplicate JSON key: " + key)
        out[key] = value
    return out
def finite(value):
    if isinstance(value, float) and not math.isfinite(value):
        raise ValueError("nonfinite JSON number")
    if isinstance(value, dict):
        for v in value.values(): finite(v)
    if isinstance(value, list):
        for v in value: finite(v)
def main():
    if len(sys.argv) != 2: raise ValueError("usage: check.py INPUT.json")
    data = json.loads(pathlib.Path(sys.argv[1]).read_text(), parse_constant=constant, object_pairs_hook=unique_object)
    finite(data)
    tools = json.loads((ROOT.parent / "tools.json").read_text())
    with tempfile.TemporaryDirectory(prefix="cue-audit-", dir=ROOT.parent / "scratch") as tmp:
        source = pathlib.Path(tmp) / "input.json"
        source.write_text(json.dumps({"input": data}, allow_nan=False))
        p = subprocess.run([tools["cue"], "export", str(ROOT/"audit.cue"), str(source), "-e", "envelope", "--out", "json"], cwd=ROOT, capture_output=True, text=True, timeout=27)
        if p.returncode:
            sys.stderr.write(p.stderr)
            return p.returncode
        result = json.loads(p.stdout)
        print(json.dumps(result["report"], separators=(",", ":")))
    return 0
if __name__ == "__main__":
    try: sys.exit(main())
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        sys.exit(2)
