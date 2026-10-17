#!/usr/bin/env python3
"""Replay frozen submissions without claiming a new blinded agent experiment."""
import argparse,json,os,shutil,subprocess,sys,tempfile
from pathlib import Path
from grade import invoke,compare,raw_catalog
from oracle import checks
ROOT=Path(__file__).resolve().parent

def main():
 ap=argparse.ArgumentParser();ap.add_argument('--round',choices=['initial','revision'],default='revision');ap.add_argument('--output',type=Path,default=ROOT/'.cache/replay.json');args=ap.parse_args()
 manifest=json.loads((ROOT/'results/protocol-manifest.json').read_text())
 if not (ROOT/'.cache/trial-host').exists():raise SystemExit('Run bootstrap.py first to build the frozen runtime host')
 results=[]
 with tempfile.TemporaryDirectory(prefix='dewdrop-replay-') as td:
  for arm in manifest['arms']:
   source=ROOT/'submissions'/arm['arm']/args.round
   if not source.exists():raise SystemExit('Missing frozen submission: '+str(source))
   cap=Path(td)/arm['arm'];shutil.copytree(ROOT/'public',cap);shutil.copytree(source,cap/'submission');(cap/'scratch').mkdir()
   tools=json.loads((cap/'tools.json').read_text());tools.update(host=str(ROOT/'.cache/trial-host'),catalog=str(ROOT/'.cache/tartan/catalog'));(cap/'tools.json').write_text(json.dumps(tools))
   env=dict(os.environ,LOGTALKHOME='/opt/homebrew/share/logtalk',LOGTALKUSER=str(cap/'.logtalk'),PYTHONDONTWRITEBYTECODE='1')
   subprocess.run(['logtalk_user_setup'],env=env,check=True,capture_output=True)
   rc,out,err,_=invoke([sys.executable,str(cap/'probe.py'),'submission/catalog'],cap,env,60)
   raw=raw_catalog(cap);ok=rc==0 and not raw
   if ok:ok=all(x['verdict']=='satisfied' for x in checks(json.loads(out)))
   row={'arm':arm['arm'],'system':arm['system'],'build_passed':ok,'build_errors':raw or ([err] if rc else []),'runs':[]}
   cases=[]
   for x in json.loads((ROOT/'results/hidden-manifest.json').read_text())['cases']:cases.append((x['id'],ROOT/'results/hidden'/(x['id']+'.json'),x['expected']))
   for name,expected in json.loads((ROOT/'results/hidden-author-expected.json').read_text()).items():cases.append((name,ROOT/'results/hidden-author'/(name+'.json'),expected))
   if rc==0:
    own=cap/'scratch/constructed.json';own.write_text(out);cases.append(('own_constructed',own,checks(json.loads(out))))
   for name,path,expected in cases:
    rc,out,err,_=invoke([sys.executable,str(cap/'submission/check.py'),str(path)],cap,env)
    errors=[f'exit {rc}: {err}'] if rc else compare(out,expected)
    row['runs'].append({'case':name,'passed':not errors,'errors':errors})
   # The four malformed-input probes remain in each recorded score directory.
   for name in ('missing_dt','zero_dt','nonfinite','unordered_time'):
    path=ROOT/'results'/args.round/arm['arm']/(name+'.json')
    rc,out,err,_=invoke([sys.executable,str(cap/'submission/check.py'),str(path)],cap,env)
    row['runs'].append({'case':name,'passed':rc!=0,'errors':[] if rc else ['malformed input accepted']})
   row['passed']=row['build_passed'] and all(x['passed'] for x in row['runs']);results.append(row)
   print(arm['arm'],arm['system'],'PASS' if row['passed'] else 'FAIL',flush=True)
 args.output.parent.mkdir(parents=True,exist_ok=True);args.output.write_text(json.dumps({'round':args.round,'agent_trial':False,'results':results},indent=2)+'\n')
 return 0 if all(r['passed'] for r in results) else 1

if __name__=='__main__':sys.exit(main())
