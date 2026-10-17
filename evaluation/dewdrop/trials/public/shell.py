#!/usr/bin/env python3
"""Common capsule command budget and transcript. Use from the capsule root."""
import hashlib,json,os,subprocess,sys,time
from pathlib import Path
ROOT=Path(__file__).resolve().parent
budget=json.loads((ROOT/'budget.json').read_text())
if len(sys.argv)!=2:sys.exit('usage: python3 shell.py COMMAND')
log=ROOT/('commands-'+budget['round']+'.jsonl')
used=len(log.read_text().splitlines()) if log.exists() else 0
if used>=budget['limit']:sys.exit('Trial command budget exhausted; submit current work.')
start=time.monotonic();env=dict(os.environ,LOGTALKHOME='/opt/homebrew/share/logtalk',LOGTALKUSER=str(ROOT/'.logtalk'),PYTHONDONTWRITEBYTECODE='1')
cmd=sys.argv[1]
with log.open('a') as f:f.write(json.dumps({'index':used+1,'command':cmd,'started':time.time()})+'\n')
try:
 p=subprocess.run(cmd,shell=True,executable='/bin/bash',cwd=ROOT,env=env,text=True,capture_output=True,timeout=120)
except subprocess.TimeoutExpired as e:
 print('Trial command exceeded 120s',file=sys.stderr);sys.exit(124)
sys.stdout.write(p.stdout);sys.stderr.write(p.stderr)
out=ROOT/'.command-results';out.mkdir(exist_ok=True)
(out/f"{budget['round']}-{used+1}.json").write_text(json.dumps({'exit_code':p.returncode,'seconds':time.monotonic()-start,'stdout':p.stdout,'stderr':p.stderr})+'\n')
sys.exit(p.returncode)
