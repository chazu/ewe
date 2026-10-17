#!/usr/bin/env python3
"""Compile actual Go mutations before dispatch. No agent sees this script/corpus."""
import copy,hashlib,json,subprocess
from pathlib import Path
from oracle import checks
ROOT=Path(__file__).resolve().parent
CACHE=ROOT/'.cache';SRC=CACHE/'tartan';HOST=ROOT/'host'
P='internal/dewdrop/simulation/pump.go'
H='internal/dewdrop/simulation/thermal/heat_exchanger.go'
T='internal/dewdrop/network/thermal/solve.go'
MUTATIONS={
 'ignored_head':(P,[('func NewPumpBinding(cfg PumpBindingConfig) *PumpBinding {','func NewPumpBinding(cfg PumpBindingConfig) *PumpBinding {\n TrialMutationHits++'),('NominalHead:           cfg.NominalHead,','NominalHead:           50000,')]),
 'failed_pump_runs':(P,[('if c.Status == component.StatusFailed {','if c.Status == component.StatusFailed { TrialMutationHits++ }; if false && c.Status == component.StatusFailed {')]),
 'double_cold_heat':(H,[('coldNode.HeatInput += units.WattsHeat(heatTransfer)','if heatTransfer != 0 { TrialMutationHits++ }; coldNode.HeatInput += units.WattsHeat(2*heatTransfer)')]),
 'no_stream_gate':(H,[('if hx.StreamCapacityRates != nil {','if hx.StreamCapacityRates != nil { a,b := hx.StreamCapacityRates(); if a == 0 || b == 0 { TrialMutationHits++ } }; if false && hx.StreamCapacityRates != nil {')]),
 'double_step':(T,[('dtSec := dt.Seconds()','TrialMutationHits++; dtSec := 2 * dt.Seconds()')]),
}

def write(path,obj):path.parent.mkdir(parents=True,exist_ok=True);path.write_text(json.dumps(obj,sort_keys=True,separators=(',',':'))+'\n')
def capture(binary,id,head):
    p=subprocess.run([str(binary),'trace',id,str(head)],capture_output=True,text=True,check=True)
    x=json.loads(p.stdout);hits=x.pop('_execution');return x,hits
def main():
    subprocess.run(['go','build','-mod=mod','-o',str(CACHE/'trial-host'),'.'],cwd=HOST,check=True)
    corpus=ROOT/'results/hidden';corpus.mkdir(parents=True,exist_ok=True)
    manifest=[]
    public,hits=capture(CACHE/'trial-host','training',30000)
    assert all(r['verdict']=='satisfied' for r in checks(public)),checks(public)
    write(ROOT/'public/healthy.json',public)
    worked=copy.deepcopy(public);worked['runs'][0]['samples'][0]['cold_q']+=10
    write(ROOT/'public/worked_violation.json',worked)
    for idx,(label,head) in enumerate([('healthy',30000),('healthy_high',60000),*[(m,37000) for m in MUTATIONS]]):
        binary=CACHE/'trial-host'
        witness=None
        if label in MUTATIONS:
            relative,replacements=MUTATIONS[label];original=(SRC/relative).read_text();modified=original
            for before,after in replacements:
                assert modified.count(before)==1,(label,before,modified.count(before))
                modified=modified.replace(before,after,1)
            target=CACHE/(label+'.go');target.write_text(modified)
            overlay=CACHE/(label+'.overlay.json');write(overlay,{'Replace':{str(SRC/relative):str(target)}})
            binary=CACHE/label
            subprocess.run(['go','build','-mod=mod','-overlay='+str(overlay),'-o',str(binary),'.'],cwd=HOST,check=True)
            witness={'file':relative,'original_sha256':hashlib.sha256(original.encode()).hexdigest(),'mutated_sha256':hashlib.sha256(modified.encode()).hexdigest(),'replacements':replacements}
        opaque='case_'+hashlib.sha256(('fixed-seed-410916:'+label).encode()).hexdigest()[:8]
        data,hits=capture(binary,opaque,head);expected=checks(data)
        if label in MUTATIONS:
            assert sum(hits.values())>0,(label,'unexercised')
            assert any(r['verdict']=='violated' for r in expected),(label,'no oracle violation')
        else:assert all(r['verdict']=='satisfied' for r in expected),(label,expected)
        write(corpus/(opaque+'.json'),data)
        manifest.append(dict(id=opaque,label=label,head=head,execution_hits=hits,source_mutation=witness,expected=expected,sha256=hashlib.sha256((corpus/(opaque+'.json')).read_bytes()).hexdigest()))
        print(label,hits,[(r['rule'],r['verdict']) for r in expected if r['verdict']!='satisfied'],flush=True)
    empty=copy.deepcopy(public);empty['id']='empty_observations'
    for r in empty['runs']:r['samples']=[]
    write(corpus/'empty_observations.json',empty)
    manifest.append(dict(id=empty['id'],label='empty',expected=checks(empty),sha256=hashlib.sha256((corpus/'empty_observations.json').read_bytes()).hexdigest()))
    write(ROOT/'results/hidden-manifest.json',{'frozen_before_dispatch':True,'cases':manifest})
    print('Frozen actual-source mutation corpus and oracle before agent dispatch.')

if __name__=='__main__':main()
