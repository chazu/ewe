#!/usr/bin/env python3
"""Transport-only adapter: strict JSON, shared CUE helper, then Prolog rules."""
import json
import math
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time


def reject_constant(token):
    raise ValueError(f"non-finite JSON number: {token}")


def finite(value):
    if isinstance(value, float) and not math.isfinite(value):
        raise ValueError("non-finite numeric input")
    if isinstance(value, dict):
        for child in value.values():
            finite(child)
    elif isinstance(value, list):
        for child in value:
            finite(child)


def prepare_input(path, deadline=None):
    """Reusable transport for Logtalk; no Dewdrop domain predicates live here."""
    deadline = deadline if deadline is not None else time.monotonic() + 28
    data = json.loads(Path(path).read_text(), parse_constant=reject_constant)
    finite(data)
    if not isinstance(data, dict):
        raise ValueError("snapshot must be a JSON object")
    helper = Path(os.environ.get("CUECHECK", str(Path(__file__).resolve().parents[2] / "shared" / "cuecheck")))
    partial = []
    for candidate in data["candidates"]:
        result = subprocess.run(
            [str(helper)], input=json.dumps({k: candidate[k] for k in ("actual", "required")}),
            text=True, capture_output=True, check=True, timeout=max(0.01, min(10, deadline - time.monotonic())),
        )
        checked = json.loads(result.stdout, parse_constant=reject_constant)
        if (type(checked.get("compatible")) is not bool or
                type(checked.get("established")) is not bool or
                not isinstance(checked.get("residual"), str)):
            raise ValueError("CUE helper returned an invalid result")
        partial.append({"id": candidate["id"], **{k: checked[k] for k in ("compatible", "established", "residual")}})
    data["partial_candidates"] = partial
    return data


def main():
    if len(sys.argv) != 2:
        raise ValueError("usage: run.py INPUT.json")
    swipl = shutil.which("swipl")
    if not swipl:
        raise RuntimeError("SWI-Prolog is required; install swi-prolog or add swipl to PATH")
    deadline = time.monotonic() + 28
    data = prepare_input(sys.argv[1], deadline)
    result = subprocess.run(
        [swipl, "-q", "-f", "none", "-s", str(Path(__file__).with_name("main.pl"))],
        input=json.dumps(data, allow_nan=False), text=True, capture_output=True,
        timeout=max(0.01, deadline - time.monotonic()),
    )
    if result.stderr:
        sys.stderr.write(result.stderr)
    if result.returncode:
        raise RuntimeError(f"SWI-Prolog evaluation failed with exit status {result.returncode}")
    report = json.loads(result.stdout, parse_constant=reject_constant)
    print(json.dumps(report, allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, RuntimeError, subprocess.SubprocessError) as exc:
        print(f"prolog lane: {exc}", file=sys.stderr)
        sys.exit(1)
