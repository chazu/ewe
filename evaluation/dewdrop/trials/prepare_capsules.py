#!/usr/bin/env python3
"""Prepare matched fresh-context capsules and freeze pre-dispatch hashes."""
import copy,hashlib,json,random,shutil,subprocess,tempfile
from pathlib import Path
from oracle import checks
ROOT=Path(__file__).resolve().parent;REPO=ROOT.parents[2]
def digest(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def write(p,x):p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')

def main():
 reference=json.loads((ROOT/'.cache/author-reference.json').read_text());assert all(r['verdict']=='satisfied' for r in checks(reference))
 authorcases={'author_valid':reference}
 for name in ['bad_head','missing_role','bad_mapping','bad_outcome']:
  d=copy.deepcopy(reference)
  if name=='bad_head':d['models'][0]['head']=123
  if name=='missing_role':d['schemas'][0]['roles'].pop()
  if name=='bad_mapping':d['profile'][0]['roles']=['nonexistent']
  if name=='bad_outcome':d['models'][0]['outcomes'][0]['failed_role']='nonexistent'
  authorcases[name]=d
 for name,d in authorcases.items():write(ROOT/'results/hidden-author'/f'{name}.json',d)
 write(ROOT/'results/hidden-author-expected.json',{name:checks(d) for name,d in authorcases.items()})
 public=ROOT/'public'
 for name in ['healthy','worked_violation']:
  d=json.loads((public/f'{name}.json').read_text());write(public/f'{name}_expected.json',{'checks':checks(d)})
 refs=public/'refs';refs.mkdir(exist_ok=True)
 source=ROOT/'.cache/tartan'
 paths=['docs/dewdrop-catalog-contract.md','internal/dewdrop/component/catalog/model.go','internal/dewdrop/component/catalog/latent_schema.go','internal/dewdrop/component/catalog/failure_profile.go','catalog/component_types/coolant_pump.yaml','catalog/simulation_models/orbital_coolant_pump.yaml','catalog/latent_schemas/std_coolant_pump.yaml']
 for p in paths:
  name=Path(p).name+('.txt' if p.endswith('.go') else '')
  shutil.copyfile(source/p,refs/name)
 shutil.copyfile(REPO/'internal/engine/README.md',refs/'ewe-engine.md');shutil.copyfile(REPO/'lang-examples/first-milestone.ewe',refs/'first-milestone.ewe')
 tools={'cue':'/tmp/dewdrop-cue-018-bin/cue','ewe':'/tmp/dewdrop-ewe','swipl':shutil.which('swipl'),'logtalk_bootstrap':'/opt/homebrew/share/logtalk/integration/logtalk_swi.pl','host':str(ROOT/'.cache/trial-host'),'catalog':str(ROOT/'.cache/tartan/catalog')}
 write(public/'tools.json',tools)
 order=['cue','ewe','prolog','logtalk'];random.Random(410916).shuffle(order)
 parent=Path(tempfile.mkdtemp(prefix='dewdrop-matched-'))
 common={str(p.relative_to(public)):digest(p) for p in sorted(public.rglob('*')) if p.is_file()}
 arms=[]
 for index,system in enumerate(order):
  ident=f'arm-{index+1}';cap=parent/ident;shutil.copytree(public,cap)
  (cap/'public').mkdir()
  for name in ['healthy.json','worked_violation.json','healthy_expected.json','worked_violation_expected.json']:shutil.copyfile(public/name,cap/'public'/name)
  (cap/'submission').mkdir();(cap/'scratch').mkdir();write(cap/'assignment.json',{'system':system,'arm':ident})
  write(cap/'budget.json',{'round':'initial','limit':25})
  env=dict(__import__('os').environ,LOGTALKHOME='/opt/homebrew/share/logtalk',LOGTALKUSER=str(cap/'.logtalk'))
  subprocess.run([shutil.which('logtalk_user_setup')],env=env,check=True,capture_output=True)
  assert all(digest(cap/path)==sha for path,sha in common.items())
  arms.append({'arm':ident,'system':system,'capsule':str(cap),'initial_budget':25,'revision_budget':10})
 freeze={str(p.relative_to(ROOT)):digest(p) for folder in ['public','results/hidden','results/hidden-author'] for p in sorted((ROOT/folder).rglob('*')) if p.is_file()}
 for name in ['PROTOCOL.md','oracle.py','grade.py','results/hidden-manifest.json','results/hidden-author-expected.json']:freeze[name]=digest(ROOT/name)
 manifest={'seed':410916,'order':order,'arms':arms,'common_files':common,'frozen_files':freeze,'fresh_context':True,'sequential':True,'no_peer_code':True}
 write(ROOT/'results/protocol-manifest.json',manifest)
 print(json.dumps(arms,indent=2))

if __name__=='__main__':main()
