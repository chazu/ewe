#!/usr/bin/env python3
"""CUE CLI adapter; generic closure and CUE expression bridge are host work."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
CUE = os.environ.get("DEWDROP_CUE", "/tmp/dewdrop-cue-018-bin/cue")


def reject_constant(value):
    raise ValueError(f"non-finite JSON number: {value}")


def closure(edges):
    """Generic finite directed graph closure; no Dewdrop rules here."""
    adjacent = {}
    for edge in edges:
        adjacent.setdefault(edge["from"], set()).add(edge["to"])
    result = []
    for source in sorted(adjacent):
        seen, pending = set(), list(adjacent[source])
        while pending:
            node = pending.pop()
            if node in seen:
                continue
            seen.add(node)
            pending.extend(adjacent.get(node, ()) - seen if node in adjacent else ())
        result.extend({"from": source, "to": target} for target in sorted(seen))
    return result


def command(args, **kwargs):
    proc = subprocess.run(args, text=True, capture_output=True, timeout=20, **kwargs)
    if proc.returncode:
        raise RuntimeError(f"{' '.join(map(str, args))}:\n{proc.stderr}")
    return proc.stdout


def export(data, expression, directory):
    payload = directory / "input.json"
    payload.write_text(json.dumps(data, allow_nan=False))
    return json.loads(command([CUE, "export", str(HERE / "rules.cue"), str(payload),
                               "-e", expression], cwd=HERE))


def main():
    if len(sys.argv) != 2:
        raise ValueError("usage: run.py INPUT.json")
    version = command([CUE, "version"])
    if "cue version v0.18.0-rc.1\n" not in version:
        raise RuntimeError("evaluation requires exactly CUE v0.18.0-rc.1")
    snapshot = json.loads(Path(sys.argv[1]).read_text(), parse_constant=reject_constant)
    helper = Path(os.environ.get("DEWDROP_CUECHECK", str(HERE.parents[1] / "shared" / "cuecheck")))
    partials = []
    for candidate in snapshot["candidates"]:
        answer = json.loads(command([str(helper)], input=json.dumps({
            "actual": candidate["actual"], "required": candidate["required"]})))
        partials.append({"id": candidate["id"], **answer})
    with tempfile.TemporaryDirectory(prefix="dewdrop-cue-") as tmp:
        directory = Path(tmp)
        data = {"input": snapshot, "partials": partials}
        edges = export(data, "preparation", directory)["graph"]
        data["closure"] = {name: closure(items) for name, items in edges.items()}
        report = export(data, "report", directory)
    # Contract arrays have set semantics; normalization is representation only.
    for items in [report["checks"], *report["answers"].values()]:
        unique = {json.dumps(item, sort_keys=True): item for item in items}
        items[:] = [unique[key] for key in sorted(unique)]
    print(json.dumps(report, allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as error:
        print(f"CUE lane error: {error}", file=sys.stderr)
        sys.exit(1)
