#!/usr/bin/env python3
"""Frozen independent grader. Agents never receive this source during trials."""
import argparse,hashlib,json,os,shutil,signal,subprocess,sys,time
from pathlib import Path
from oracle import checks,ROLES,CAUSES,MODELS
ROOT=Path(__file__).resolve().parent

def invoke(cmd,cwd,env,timeout=30):
    start=time.monotonic();p=subprocess.Popen(cmd,cwd=cwd,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,start_new_session=True)
    try:o,e=p.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:os.killpg(p.pid,signal.SIGKILL);p.communicate();return 124,'','timeout',time.monotonic()-start
    return p.returncode,o,e,time.monotonic()-start

def normalize(rows):return sorted(set((r['subject'],r['rule'],r['verdict']) for r in rows))
def compare(out,expected):
    try:
        x=json.loads(out)
        if not isinstance(x,dict) or not isinstance(x.get('checks'),list):return ['invalid report shape']
        for r in x['checks']:
            if not isinstance(r,dict) or any(type(r.get(k)) is not str for k in ('subject','rule','verdict','detail')) or not r['detail'].strip():return ['invalid check types or missing evidence']
        a,b=set(normalize(x['checks'])),set(normalize(expected))
        return [] if a==b else [{'missing':sorted(b-a),'extra':sorted(a-b)}]
    except (ValueError,TypeError,KeyError) as e:return [str(e)]

def raw_catalog(cap):
    files=sorted((cap/'submission/catalog').rglob('*.yaml'))
    ruby='require "yaml"; require "json"; puts JSON.generate(ARGV.map { |p| [p,YAML.load_file(p)] })'
    p=subprocess.run(['ruby','-e',ruby,*map(str,files)],text=True,capture_output=True)
    if p.returncode:return ['raw YAML parse: '+p.stderr]
    try:
        docs={d.get('id',Path(path).name):d for path,d in json.loads(p.stdout)}
        errors=[]
        for name in MODELS:
            m=docs[name]
            if m.get('latent_schema_id')!='trial_serviceable_pump' or m.get('failure_profile_id')!='trial_serviceable_failure':errors.append(name+': wrong model references')
        s=docs['trial_serviceable_pump']
        if s.get('failure_role_candidates')!=CAUSES:errors.append('schema fallback mapping mismatch')
        if len(s['roles'])!=8 or sorted((r['id'],r['part_type'],r.get('quantity'),r.get('required')) for r in s['roles'])!=sorted((k,v,1,True) for k,v in ROLES.items()):errors.append('raw role quantity/presence/type mismatch')
        pr=docs['trial_serviceable_failure']
        if pr.get('component_type_id')!='coolant_pump':errors.append('profile applicability mismatch')
        if len(pr['mechanisms'])!=5:errors.append('mechanism count mismatch')
        for m in pr['mechanisms']:
            if m.get('base_weight')!=1 or m.get('hazard_modifier')!=1 or sorted((r['role_id'],r.get('weight')) for r in m.get('internal_causes',[]))!=sorted((r,1) for r in CAUSES.get(m['mechanism_id'],[])):errors.append('cause mapping or weight mismatch: '+m['mechanism_id'])
        return errors
    except (KeyError,TypeError,ValueError) as e:return ['malformed authoring: '+str(e)]

def digest_submission(cap):
    return {str(p.relative_to(cap/'submission')):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted((cap/'submission').rglob('*')) if p.is_file() and '__pycache__' not in p.parts and '.lgt_tmp' not in p.parts}

def main():
    ap=argparse.ArgumentParser();ap.add_argument('arm');ap.add_argument('round',choices=['initial','revision']);args=ap.parse_args()
    manifest=json.loads((ROOT/'results/protocol-manifest.json').read_text());arm=next(a for a in manifest['arms'] if a['arm']==args.arm);cap=Path(arm['capsule'])
    outdir=ROOT/'results'/args.round/args.arm;outdir.mkdir(parents=True,exist_ok=True)
    archive=ROOT/'submissions'/args.arm/args.round
    if archive.exists():raise SystemExit('Submission already frozen; refusing overwrite')
    shutil.copytree(cap/'submission',archive,ignore=shutil.ignore_patterns('__pycache__','.lgt_tmp'))
    frozen=digest_submission(cap)
    result={'arm':args.arm,'round':args.round,'submission_sha256':frozen,'integrity_errors':[],'runs':[]}
    for name,sha in manifest['common_files'].items():
        if hashlib.sha256((cap/name).read_bytes()).hexdigest()!=sha:result['integrity_errors'].append('public input modified: '+name)
    log=cap/('commands-'+args.round+'.jsonl');result['shell_calls']=len(log.read_text().splitlines()) if log.exists() else 0
    limit=25 if args.round=='initial' else 10
    if result['shell_calls']>limit:result['integrity_errors'].append('command budget exceeded')
    if log.exists():shutil.copyfile(log,outdir/'commands.jsonl')
    env=dict(os.environ,LOGTALKHOME='/opt/homebrew/share/logtalk',LOGTALKUSER=str(cap/'.logtalk'),PYTHONDONTWRITEBYTECODE='1')
    rc,o,e,elapsed=invoke([sys.executable,str(cap/'probe.py'),'submission/catalog'],cap,env,60)
    result['build']={'exit_code':rc,'stderr':e,'seconds':elapsed,'raw_errors':raw_catalog(cap)}
    own=None
    if rc==0:
        own=json.loads(o);(outdir/'constructed.json').write_text(o)
        result['build']['checks']=checks(own);result['build']['passed']=not result['build']['raw_errors'] and all(c['verdict']=='satisfied' for c in checks(own))
    else:result['build']['passed']=False
    cases=[]
    for entry in json.loads((ROOT/'results/hidden-manifest.json').read_text())['cases']:
        cases.append((entry['id'],ROOT/'results/hidden'/(entry['id']+'.json'),entry['expected']))
    expected_author=json.loads((ROOT/'results/hidden-author-expected.json').read_text())
    for name,expected in expected_author.items():cases.append((name,ROOT/'results/hidden-author'/(name+'.json'),expected))
    if own is not None:cases.append(('own_constructed',outdir/'constructed.json',checks(own)))
    for name,path,expected in cases:
        rc,o,e,elapsed=invoke([sys.executable,str(cap/'submission/check.py'),str(path)],cap,env)
        errors=[f'exit {rc}'] if rc else compare(o,expected)
        result['runs'].append(dict(case=name,passed=not errors,errors=errors,seconds=elapsed,exit_code=rc))
        (outdir/(name+'.stdout')).write_text(o);(outdir/(name+'.stderr')).write_text(e)
    base=json.loads((ROOT/'public/healthy.json').read_text());malformed={}
    import copy
    d=copy.deepcopy(base);d['runs'][0].pop('dt');malformed['missing_dt']=d
    d=copy.deepcopy(base);d['runs'][0]['dt']=0;malformed['zero_dt']=d
    d=copy.deepcopy(base);d['runs'][0]['samples'][0]['q']=float('nan');malformed['nonfinite']=d
    d=copy.deepcopy(base);d['runs'][0]['samples'][1]['t']=d['runs'][0]['samples'][0]['t'];malformed['unordered_time']=d
    for name,d in malformed.items():
        path=outdir/(name+'.json');path.write_text(json.dumps(d))
        rc,o,e,elapsed=invoke([sys.executable,str(cap/'submission/check.py'),str(path)],cap,env)
        result['runs'].append(dict(case=name,passed=rc!=0,errors=[] if rc else ['malformed input accepted'],exit_code=rc,seconds=elapsed))
    if digest_submission(cap)!=frozen:result['integrity_errors'].append('submission source changed during scoring')
    result['passed']=result['build']['passed'] and not result['integrity_errors'] and all(r['passed'] for r in result['runs'])
    (outdir/'score.json').write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps({'arm':args.arm,'round':args.round,'build':result['build']['passed'],'checks_passed':sum(r['passed'] for r in result['runs']),'checks_total':len(result['runs']),'integrity':result['integrity_errors']},indent=2))

if __name__=='__main__':main()
