#!/usr/bin/env python3
"""Build local adapters. Optional RC installation never replaces global CUE."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT=Path(__file__).resolve().parent
REPO=ROOT.parents[1]
ap=argparse.ArgumentParser();ap.add_argument('--install-cue',action='store_true');args=ap.parse_args()
for tool in ('go','swipl','logtalk_user_setup'):
    if not shutil.which(tool):sys.exit(f'Missing {tool}; see README setup prerequisites')
cue=Path(os.environ.get('DEWDROP_CUE','/tmp/dewdrop-cue-018-bin/cue'))
if args.install_cue:
    cue.parent.mkdir(parents=True,exist_ok=True)
    env=dict(os.environ,GOBIN=str(cue.parent))
    subprocess.run(['go','install','cuelang.org/go/cmd/cue@v0.18.0-rc.1'],env=env,check=True)
if not cue.is_file():sys.exit('CUE RC not found; rerun with --install-cue or set DEWDROP_CUE')
version=subprocess.check_output([str(cue),'version'],text=True)
if 'cue version v0.18.0-rc.1\n' not in version:sys.exit('Expected CUE v0.18.0-rc.1')
for out,pkg in [(ROOT/'shared/cuecheck','./evaluation/dewdrop/shared/cuecheckcmd'),(Path(os.environ.get('EWE_BIN','/tmp/dewdrop-ewe')),'./cmd/ewe')]:
    subprocess.run(['go','build','-o',str(out),pkg],cwd=REPO,check=True)
subprocess.run([sys.executable,str(ROOT/'lanes/logtalk/setup.py')],check=True)
print('Ready: four-lane acceptance runner; global CUE and root go.mod unchanged.')
