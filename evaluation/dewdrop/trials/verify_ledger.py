#!/usr/bin/env python3
"""Verify recorded experiment integrity independently of language verdicts."""
import hashlib,json
from pathlib import Path
ROOT=Path(__file__).resolve().parent
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def main():
 manifest=json.loads((ROOT/'results/protocol-manifest.json').read_text())
 errors=[];summary=[]
 for path,expected in manifest['frozen_files'].items():
  if sha(ROOT/path)!=expected:errors.append('frozen coordinator input changed: '+path)
 tools=json.loads((ROOT/'public/tools.json').read_text())
 for name,expected in manifest['tools'].items():
  if sha(Path(tools[name]))!=expected:errors.append('tool changed: '+name)
 for arm in manifest['arms']:
  initial=None
  cap=Path(arm['capsule'])
  if cap.exists():
   for path,expected in manifest['common_files'].items():
    if sha(cap/path)!=expected:errors.append(arm['arm']+' public file changed: '+path)
  for round_,limit in [('initial',25),('revision',10)]:
   score=json.loads((ROOT/'results'/round_/arm['arm']/'score.json').read_text())
   archive=ROOT/'submissions'/arm['arm']/round_
   for path,expected in score['submission_sha256'].items():
    if sha(archive/path)!=expected:errors.append(arm['arm']+' archive mismatch: '+path)
   if score['shell_calls']>limit:errors.append(arm['arm']+' budget exceeded')
   errors.extend(score['integrity_errors'])
   if round_=='initial':initial=score['submission_sha256']
   summary.append({'arm':arm['arm'],'system':arm['system'],'round':round_,'build_passed':score['build']['passed'],'passed':score['passed'],'cases_passed':sum(r['passed'] for r in score['runs']),'cases_total':len(score['runs']),'shell_calls':score['shell_calls'],'source_unchanged_from_initial':score['submission_sha256']==initial})
 result={'integrity_passed':not errors,'errors':errors,'summary':summary,'limits':'File hashes and logged budgets are verified. Per-agent read isolation is instructional; token budgets and model randomness are not measured.'}
 (ROOT/'results/integrity-final.json').write_text(json.dumps(result,indent=2)+'\n')
 print(json.dumps(result,indent=2));return 0 if not errors else 1
if __name__=='__main__':raise SystemExit(main())
