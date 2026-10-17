#!/usr/bin/env python3
"""One-time lane-local Logtalk user setup, outside evaluation timing."""
import shutil
import subprocess
import sys
from run import HERE, environment

tool = shutil.which("logtalk_user_setup")
if not tool:
    sys.exit("logtalk_user_setup missing; install Logtalk first")
(HERE / ".cache").mkdir(exist_ok=True)
if not (HERE / ".cache" / "user" / "VERSION.txt").exists():
    subprocess.run([tool], env=environment(), check=True, timeout=60)
else:
    print("Lane-local Logtalk user directory already initialized")
