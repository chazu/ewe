#!/usr/bin/env python3
"""Run native Logtalk policy tests; nonzero on a failed or errored check."""
import subprocess
from run import HERE, command, environment

subprocess.run(command("logtalk_load(tests),policy_tests::run"),
               cwd=HERE, env=environment(), check=True, timeout=30)
