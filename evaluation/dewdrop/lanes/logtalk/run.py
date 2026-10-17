#!/usr/bin/env python3
"""Shared Prolog/CUE transport, with native Logtalk policy dispatch."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("prolog_transport", HERE.parent / "prolog" / "run.py")
transport = importlib.util.module_from_spec(spec)
spec.loader.exec_module(transport)


def environment():
    env = os.environ.copy()
    # Never initialize or mutate the user's global ~/logtalk installation.
    env["LOGTALKUSER"] = str(HERE / ".cache" / "user")
    return env


def executable():
    tool = shutil.which("swilgt")
    if not tool:
        raise RuntimeError("Logtalk on SWI-Prolog is required; install logtalk and swi-prolog")
    if not (HERE / ".cache" / "user" / "VERSION.txt").exists():
        raise RuntimeError("run python3 evaluation/dewdrop/lanes/logtalk/setup.py first")
    return tool


def command(goal):
    return [executable(), "-q", "-f", "none", "-g",
            "set_logtalk_flag(report,off),logtalk_load(policies),consult('main.pl')," + goal,
            "-t", "halt"]


def main():
    if len(sys.argv) != 2:
        raise ValueError("usage: run.py INPUT.json")
    executable()
    deadline = time.monotonic() + 28
    data = transport.prepare_input(sys.argv[1], deadline)
    result = subprocess.run(command("main"), cwd=HERE, env=environment(),
        input=json.dumps(data, allow_nan=False), text=True, capture_output=True,
        timeout=max(0.01, deadline - time.monotonic()))
    if result.stderr:
        sys.stderr.write(result.stderr)
    if result.returncode:
        raise RuntimeError(f"Logtalk evaluation failed with exit status {result.returncode}")
    report = json.loads(result.stdout, parse_constant=transport.reject_constant)
    print(json.dumps(report, allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, RuntimeError, subprocess.SubprocessError) as exc:
        print(f"logtalk lane: {exc}", file=sys.stderr)
        sys.exit(1)
