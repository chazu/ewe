"""Coordinator-only independent acceptance predicates; never in agent capsules."""
import math

ROLES={'stator':'stator','rotor':'rotor','bearing_front':'bearing','bearing_rear':'bearing','containment_shell':'housing','impeller':'impeller','pump_housing':'pressure_vessel','controller_board':'pcb'}
CAUSES={'pump_bearing_wear':['bearing_front','bearing_rear'],'motor_burnout':['stator'],'seal_degradation':['containment_shell'],'impeller_erosion':['impeller'],'controller_failure':['controller_board']}
MODELS={'trial_coolant_eco':(30000,.0002),'trial_coolant_boost':(60000,.0004)}

def author_checks(d):
    rows=[]
    def add(s,r,ok):rows.append(dict(subject=s,rule=r,verdict='satisfied' if ok else 'violated'))
    for name,(head,flow) in MODELS.items():
        selected=[m for m in d['models'] if m['id']==name]
        m=selected[0] if len(selected)==1 else {}
        ok=bool(m) and all(m.get(k)==v for k,v in dict(type='coolant_pump',manufacturer='orbital_systems',quality_tier='standard',schema='trial_serviceable_pump',profile='trial_serviceable_failure').items()) and abs(m['head']-head)<=1e-9 and abs(m['flow_rate']-flow)<=1e-9
        add(name,'model_contract',ok)
        outcomes=m.get('outcomes',[])
        ok=len(outcomes)==5 and sorted(o['mechanism'] for o in outcomes)==sorted(CAUSES)
        for o in outcomes:
            ps=o['parts']
            ok=ok and len(ps)==8 and sorted((p['id'],p['type']) for p in ps)==sorted(ROLES.items()) and o['failed_role'] in CAUSES.get(o['mechanism'],[])
        add(name,'materialization_contract',ok)
    ss=[s for s in d['schemas'] if s['id']=='trial_serviceable_pump']
    ok=len(ss)==1 and len(ss[0]['roles'])==8 and sorted((r['id'],r['type'],r['quantity'],r['required']) for r in ss[0]['roles'])==sorted((k,v,1,True) for k,v in ROLES.items())
    add('trial_serviceable_pump','anatomy_contract',ok)
    ps=d['profile'];ok=len(ps)==5 and sorted(p['mechanism'] for p in ps)==sorted(CAUSES)
    for p in ps:ok=ok and sorted(p['roles'])==sorted(CAUSES.get(p['mechanism'],[])) and p['weight']==1 and p['hazard_modifier']==1
    add('trial_serviceable_failure','failure_contract',ok)
    return rows

RULES=('pump_affinity','heat_balance','stream_limit','thermal_energy','operating_response','off_response','failure_response')

def trace_checks(d):
    rows=[]
    def add(s,r,ok):rows.append(dict(subject=s,rule=r,verdict='unknown' if ok is None else ('satisfied' if ok else 'violated')))
    pairs={}
    for run in d['runs']:
        pairs.setdefault(run['pair'],[]).append(run)
        ss=run['samples'];rid=run['id']
        if not ss:
            for r in RULES:add(rid,r,None)
            continue
        affine=[]
        for s in ss:
            expected=0 if s['failed'] else 1.5*run['nominal_head']*min(s['speed']/run['nominal_speed'],1.2)**2
            affine.append(abs(s['head']-expected)<=max(.001,abs(expected)*1e-6))
        add(rid,'pump_affinity',all(affine))
        add(rid,'heat_balance',all(abs(s['hot_q']+s['cold_q'])<=1e-6 and abs(s['q']-s['cold_q'])<=1e-6 and abs(s['q']+s['hot_q'])<=1e-6 for s in ss))
        add(rid,'stream_limit',all(-1e-6<=s['q']<=max(0,s['mcp']*s['delta_t'])+1e-6 for s in ss))
        add(rid,'thermal_energy',all(abs((s[n]-s[n+'_before'])*s[n+'_capacity']-s[n+'_q']*run['dt'])<=1e-5 for s in ss for n in ('hot','cold')))
        phases=[[s for s in ss if s['phase']==p] for p in ('active','recovery','restored')]
        bad=any(p and not any(s['flow']>1e-5 for s in p) for p in phases)
        add(rid,'operating_response',False if bad else (None if any(not p for p in phases) else True))
        active=[abs(s['flow']) for s in ss if s['phase']=='active'];off=[abs(s['flow']) for s in ss if s['phase']=='off' and s['t']>=5.5]
        add(rid,'off_response',None if not active or not off else max(active)>0 and max(off)<=.1*max(active))
        failed=[s for s in ss if s['phase']=='failed']
        add(rid,'failure_response',None if not failed else all(abs(s['head'])<=.001 and abs(s['flow'])<=1e-9 for s in failed))
    for pair,rs in pairs.items():
        if len(rs)!=2 or not all(r['samples'] for r in rs):add(pair,'dt_agreement',None);continue
        a,b=[max(r['samples'],key=lambda s:s['t']) for r in rs]
        add(pair,'dt_agreement',rs[0]['dt']!=rs[1]['dt'] and abs(a['hot']-b['hot'])<=.1 and abs(a['cold']-b['cold'])<=.1 and abs(a['flow']-b['flow'])<=max(1e-8,.02*max(abs(a['flow']),abs(b['flow']))))
    return rows

def checks(d):return author_checks(d) if d['kind']=='author' else trace_checks(d)
