#!/usr/bin/env python3
"""Acceptance runner. Never regenerates expectations from implementation outputs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time

ROOT=Path(__file__).resolve().parent
ANSWER_KEYS=('descendants','shared_dependencies','failure_candidates','confirmed','partial_candidates')


def execute(command, timeout=30, text=None):
    started=time.monotonic()
    p=subprocess.Popen(command,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,start_new_session=True)
    try:
        out,err=p.communicate(text,timeout=timeout)
    except subprocess.TimeoutExpired:
        os.killpg(p.pid,signal.SIGKILL);p.communicate()
        raise RuntimeError(f'process group exceeded {timeout}s')
    return p.returncode,out,err,time.monotonic()-started


def keyed(rows, fields):
    return sorted(set(tuple(row[k] for k in fields) for row in rows))


def helper(actual,required):
    rc,out,err,_=execute([str(ROOT/'shared/cuecheck')],10,json.dumps(dict(actual=actual,required=required)))
    if rc:raise ValueError(f'constraint helper failed: {err}')
    return json.loads(out)


def compare(report,expected,snapshot,lane):
    errors=[]
    # Python considers 0 == False and 1 == True; enforce types before equality.
    if not isinstance(report,dict) or not isinstance(report.get('checks'),list) or not isinstance(report.get('answers'),dict):
        return ['malformed report shape']
    for row in report['checks']:
        if not isinstance(row,dict) or any(type(row.get(k)) is not str for k in ('subject','rule','verdict','detail')):
            return ['malformed check types']
    for name in ANSWER_KEYS:
        if not isinstance(report['answers'].get(name),list):return [f'missing/malformed {name} array']
        for row in report['answers'][name]:
            if not isinstance(row,dict):return [f'malformed {name} row']
            fields={'descendants':('schema','type'),'shared_dependencies':('query','dependency'),'failure_candidates':('query','role'),'confirmed':('subject','role'),'partial_candidates':('id','residual')}[name]
            if any(type(row.get(k)) is not str for k in fields):return [f'malformed {name} string fields']
            if name=='partial_candidates' and any(type(row.get(k)) is not bool for k in ('compatible','established')):return ['candidate verdicts must be boolean']
    if report.get('case_id')!=snapshot['id'] or report.get('system')!=lane:errors.append('case/system identity mismatch')
    if report.get('evaluation',{}).get('status')!='complete':errors.append('evaluation not complete')
    want=keyed(expected['checks'],('subject','rule','verdict'));got=keyed(report['checks'],('subject','rule','verdict'))
    if want!=got:
        errors.append(f'checks missing={sorted(set(want)-set(got))[:12]} extra={sorted(set(got)-set(want))[:12]}')
    if any(not isinstance(c.get('detail'),str) or not c['detail'].strip() for c in report['checks']):errors.append('empty/missing witness detail')
    for name,fields in [('descendants',('schema','type')),('shared_dependencies',('query','dependency')),('failure_candidates',('query','role')),('confirmed',('subject','role')),('partial_candidates',('id','compatible','established'))]:
        want=keyed(expected['answers'][name],fields);got=keyed(report['answers'][name],fields)
        if want!=got:errors.append(f'{name}: expected {want}, got {got}')
    # Check residuals in both directions, not just whether they satisfy requirement.
    # Otherwise a lane could arbitrarily choose a concrete value and appear correct.
    inputs={c['id']:c for c in snapshot['candidates']}
    for c in report['answers']['partial_candidates']:
        if not c['compatible']:
            if c.get('residual'):errors.append(f"{c['id']}: conflicting candidate has residual")
            continue
        source=inputs[c['id']];wanted=f"({source['actual']}) & ({source['required']})"
        if not c.get('residual'):errors.append(f"{c['id']}: missing residual");continue
        left=helper(c['residual'],wanted);right=helper(wanted,c['residual'])
        if not (left['established'] and right['established']):errors.append(f"{c['id']}: residual not equivalent to unification")
    return errors


def main():
    ap=argparse.ArgumentParser();ap.add_argument('--lanes',nargs='+',choices=['cue','ewe','prolog','logtalk'],default=['cue','ewe','prolog','logtalk']);ap.add_argument('--cases',nargs='*');ap.add_argument('--output',default=str(ROOT/'results/latest'));args=ap.parse_args()
    output=Path(args.output);output.mkdir(parents=True,exist_ok=True)
    manifest_path=ROOT/'fixtures/manifest.json'
    manifest=json.loads(manifest_path.read_text());summary={'contract':manifest['contract'],'manifest_sha256':hashlib.sha256(manifest_path.read_bytes()).hexdigest(),'results':[],'timing_note':'Single acceptance runs, not a controlled performance benchmark. Compilation/setup excluded.','malformed':[]}
    known={entry['id'] for entry in manifest['cases']}
    if args.cases is not None:
        if not args.cases:ap.error('--cases must select at least one fixture')
        unknown=set(args.cases)-known
        if unknown:ap.error(f'unknown fixture IDs: {sorted(unknown)}')
    if not known:ap.error('fixture manifest is empty')
    for entry in manifest['cases']:
        if args.cases and entry['id'] not in args.cases:continue
        fixture=ROOT/'fixtures/cases'/f"{entry['id']}.json";exp=ROOT/'fixtures/expected'/fixture.name
        for path,key in [(fixture,'sha256'),(exp,'expected_sha256')]:
            if hashlib.sha256(path.read_bytes()).hexdigest()!=entry[key]:raise RuntimeError(f'frozen manifest hash mismatch: {path}')
        snapshot=json.loads(fixture.read_text());expected=json.loads(exp.read_text())
        for lane in args.lanes:
            row={'lane':lane,'case':entry['id'],'passed':False}
            try:
                rc,out,err,elapsed=execute([sys.executable,str(ROOT/'lanes'/lane/'run.py'),str(fixture)])
                row.update(seconds=round(elapsed,6),exit_code=rc)
                artifact=output/lane;artifact.mkdir(exist_ok=True)
                (artifact/f"{entry['id']}.stdout").write_text(out);(artifact/f"{entry['id']}.stderr").write_text(err)
                if rc:row['errors']=[f'nonzero exit {rc}: {err[-1800:]}']
                else:
                    report=json.loads(out);row['errors']=compare(report,expected,snapshot,lane);row['passed']=not row['errors'];row['checks']=len(report['checks'])
            except (OSError,RuntimeError,ValueError,KeyError,TypeError) as exc:row['errors']=[str(exc)]
            summary['results'].append(row)
            print(f"{'PASS' if row['passed'] else 'FAIL'} {lane:8s} {entry['id']}",flush=True)
            if not row['passed']:print('\n'.join(row['errors']),flush=True)
    # Malformed snapshots must never look like a successful empty check set.
    baseline=json.loads((ROOT/'fixtures/cases/real_catalog.json').read_text())
    malformed={}
    missing=dict(baseline);missing.pop('schemas');malformed['missing_schemas']=json.dumps(missing)
    nonfinite=json.loads(json.dumps(baseline));nonfinite['traces'][0]['samples'][0]['input_w']=float('nan');malformed['nonfinite']=json.dumps(nonfinite)
    with tempfile.TemporaryDirectory(prefix='dewdrop-malformed-') as td:
        for kind,content in malformed.items():
            path=Path(td)/(kind+'.json');path.write_text(content)
            for lane in args.lanes:
                try:
                    rc,out,err,elapsed=execute([sys.executable,str(ROOT/'lanes'/lane/'run.py'),str(path)])
                    passed=rc!=0 or json.loads(out).get('evaluation',{}).get('status') in ('error','incomplete')
                    summary['malformed'].append(dict(lane=lane,case=kind,passed=passed,exit_code=rc))
                except RuntimeError as exc:summary['malformed'].append(dict(lane=lane,case=kind,passed=False,error=str(exc)))
    summary['passed']=all(r['passed'] for group in ('results','malformed') for r in summary[group])
    (output/'summary.json').write_text(json.dumps(summary,indent=2)+'\n')
    print(f"Reports: {output}; overall {'PASS' if summary['passed'] else 'FAIL'}")
    return 0 if summary['passed'] else 1


if __name__=='__main__':sys.exit(main())
