#!/usr/bin/env python3
"""Freeze a labeled corpus from the read-only Go capture, without lane outputs."""
import copy
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    # Keep individual fact/check rows on one line so frozen variants are reviewable.
    def render(x,level=0):
        pad='  '*level
        if isinstance(x,dict):
            if all(not isinstance(v,(dict,list)) for v in x.values()):return json.dumps(x,sort_keys=True,allow_nan=False)
            return '{\n'+',\n'.join(pad+'  '+json.dumps(k)+': '+render(v,level+1) for k,v in sorted(x.items()))+'\n'+pad+'}'
        if isinstance(x,list):
            if all(not isinstance(v,(dict,list)) for v in x):return json.dumps(x,allow_nan=False)
            return '[\n'+',\n'.join(pad+'  '+render(v,level+1) for v in x)+'\n'+pad+']'
        return json.dumps(x,allow_nan=False)
    path.write_text(render(value)+'\n')


def closure(edges, source):
    seen, pending = set(), list(edges.get(source, ()))
    while pending:
        node = pending.pop()
        if node not in seen:
            seen.add(node)
            pending.extend(edges.get(node, ()))
    return seen


def expected(data):
    """Independent finite reference, reviewed against named mutation assertions.

    This generates frozen expectations; the acceptance runner never runs it.
    Candidate expectations below are authored, not produced by a lane/helper.
    """
    schemas = {s['id']: s for s in data['schemas']}
    types = {t['id']: t['schema'] for t in data['types']}
    edges = {s['id']: {types[r['type']] for r in s['roles'] if types.get(r['type'])} for s in data['schemas']}
    reach = {s: closure(edges, s) for s in schemas}
    checks = set()

    def check(subject, rule, verdict):
        checks.add((subject, rule, verdict))

    def exists(schema, role):
        if any(r['id'] == role for r in schemas[schema]['roles']):
            return 'satisfied'
        return 'violated' if data['complete']['roles'] else 'unknown'

    for s in data['schemas']:
        ids = [r['id'] for r in s['roles']]
        check(s['id'], 'role_ids_unique', 'satisfied' if len(ids) == len(set(ids)) else 'violated')
        check(s['id'], 'anatomy_acyclic', 'violated' if s['id'] in reach[s['id']] else 'satisfied')
        for r in s['roles']:
            check(s['id']+'/'+r['id'], 'quantity_positive', 'satisfied' if r['quantity'] > 0 else 'violated')
        for f in s['failures']:
            for role in f['roles']:
                check(s['id']+'/'+f['mechanism']+'/'+role, 'candidate_role_exists', exists(s['id'], role))
    for r in data['requirements']:
        count = sum(x['quantity'] for x in schemas[r['schema']]['roles'] if x['type'] == r['type'])
        verdict = 'satisfied' if count >= r['minimum'] else ('violated' if data['complete']['roles'] else 'unknown')
        check(r['subject'], 'required:'+r['id'], verdict)
    for a in data['assemblies']:
        for schema in reach[a['schema']]:
            check(a['id'], 'runtime_nested:'+schema, 'satisfied' if a['runtime_nested'] else 'violated')
    candidates = set()
    for q in data['failure_queries']:
        roles = q['override_roles'] if q['override'] else next((f['roles'] for f in schemas[q['schema']]['failures'] if f['mechanism'] == q['mechanism']), [])
        check(q['id'], 'failure_mapping', 'satisfied' if roles else 'violated')
        for r in roles:
            candidates.add((q['id'], r))
            if q['override']:
                check(q['id'], 'effective_role:'+r, exists(q['schema'], r))
    for t in data['traces']:
        verdict = 'unknown' if not t['samples'] else 'satisfied'
        for s in t['samples']:
            if abs(s['input_w']-s['output_w']-s['loss_w']-s['stored_delta_w']) > t['tolerance_w']:
                verdict = 'violated'
        check(t['id'], 'power_balance', verdict)
        if 'output_bounds' in t:
            bounds=t['output_bounds']
            verdict='unknown' if not t['samples'] else ('satisfied' if all(bounds['min']<=s['output_w']<=bounds['max'] for s in t['samples']) else 'violated')
            check(t['id'],'output_bounds',verdict)
    deps = {}
    for e in data['dependencies']:
        if e['kind'] in ('power', 'drive', 'fluid'):
            deps.setdefault(e['from'], set()).add(e['to'])
    shared = [{'query': q['id'], 'dependency': d} for q in data['dependency_queries'] for d in sorted(closure(deps, q['left']) & closure(deps, q['right']))]
    descendants = [{'schema': s, 'type': t} for s in sorted(schemas) for t in sorted({r['type'] for n in (reach[s] | {s}) for r in schemas[n]['roles']})]
    partial = [dict(id=c['id'], compatible=c['id'] != 'conflict', established=c['id'] == 'known', residual_required=c['required']) for c in data['candidates']]
    return {'case_id': data['id'], 'checks': [dict(subject=s, rule=r, verdict=v) for s, r, v in sorted(checks)], 'answers': {'descendants': descendants, 'shared_dependencies': shared, 'failure_candidates': [dict(query=q, role=r) for q, r in sorted(candidates)], 'confirmed': [dict(subject=o['subject'], role=o['role']) for o in data['observations'] if o['status'] == 'failed'], 'partial_candidates': partial}}


def main():
    capture = json.loads((ROOT/'fixtures/source-capture.json').read_text())
    # Reviewed fixture operating contracts, independent of measured values.
    for trace in capture['traces']:
        if trace['id'] in ('converter_normal','converter_recovered','converter_restored'):
            trace['output_bounds']={'min':200,'max':260}
        elif trace['id']=='converter_light_load':
            trace['output_bounds']={'min':1,'max':4}
        else:
            trace['output_bounds']={'min':-0.000001,'max':0.000001}
    base = dict(id='real_catalog', complete={'roles': True}, types=capture['types'], schemas=capture['schemas'], assemblies=[dict(id='pump', schema='std_centrifugal_pump', runtime_nested=capture['runtime_nested'])], requirements=[dict(id='pump_bearings', subject='pump', schema='std_centrifugal_pump', type='bearing', minimum=2)], failure_queries=[dict(id='seizure', subject='pump', schema='std_centrifugal_pump', mechanism='shaft_seize', override=False, override_roles=[])], observations=[], dependencies=capture['dependencies'], dependency_queries=[dict(id='pumps', left='loop_pump_a', right='loop_pump_b')], candidates=[dict(id='partial', actual='{pressure: number & >=100000}', required='{pressure: >=200000}'), dict(id='known', actual='{pressure: 250000}', required='{pressure: >=200000}'), dict(id='conflict', actual='{pressure: 150000}', required='{pressure: >=200000}'), dict(id='default_is_not_evidence', actual='{mode: *"dev" | "production"}', required='{mode: "production"}')], traces=capture['traces'])
    cases = []

    def case(name, description, mutate=lambda d: None, synthetic=True):
        d = copy.deepcopy(base); d['id'] = name
        mutate(d)
        d['_provenance'] = {'description': description, 'synthetic_variant': synthetic, 'capture_sha256': hashlib.sha256((ROOT/'fixtures/source-capture.json').read_bytes()).hexdigest()}
        cases.append(d)
        return d

    def pump(d):
        return next(s for s in d['schemas'] if s['id'] == 'std_centrifugal_pump')

    case('real_catalog', 'Real catalog, actual unsupported nested capability, real settled converter measurements', synthetic=False)
    case('inspected', 'Actual resolver failure attribution revealed by inspection', lambda d: d.update(observations=capture['inspection']), synthetic=False)
    case('missing_bearing', 'Remove a required bearing from a complete catalog snapshot', lambda d: pump(d)['roles'].pop(2))
    def unknown(d):
        pump(d)['roles'].pop(2);d['complete']['roles']=False
    case('unknown_bearing', 'Same absent row but deliberately partial observation must remain unknown', unknown)
    case('duplicate_role', 'Duplicate a role ID', lambda d: pump(d)['roles'].append(copy.deepcopy(pump(d)['roles'][0])))
    case('invalid_quantity', 'Explicit zero quantity in effective snapshot', lambda d: pump(d)['roles'][0].update(quantity=0))
    case('bad_candidate', 'Schema failure refers to a nonexistent role', lambda d: pump(d)['failures'][0]['roles'].append('nonexistent'))
    def cycle(d):
        d['types'].append(dict(id='recursive_fixture_part',schema='std_centrifugal_pump'))
        pump(d)['roles'].append(dict(id='cycle',type='recursive_fixture_part',quantity=1))
    case('schema_cycle', 'Introduce an explicit forbidden anatomy cycle', cycle)
    case('profile_override', 'Controlled model override replaces schema candidates', lambda d: d['failure_queries'][0].update(override=True, override_roles=['shaft']))
    case('bad_override', 'Controlled override names an absent role', lambda d: d['failure_queries'][0].update(override=True, override_roles=['nonexistent']))
    case('missing_mapping', 'A recorded failure has no authored attribution mapping', lambda d: d['failure_queries'][0].update(mechanism='unmapped_fixture_failure'))
    def independent(d):
        for e in d['dependencies']:
            if e['from']=='pump_motor_b' and e['kind']=='power':e['to']='independent_bus'
    case('independent_power', 'Move motor B to an independent source; shared power finding disappears', independent)
    case('adjacency_only', 'Physical proximity is not a dependency', lambda d: d['dependencies'].append({'from':'loop_pump_b','to':'pump_motor_a','kind':'adjacency'}))
    def corrupt(d):
        d['traces'][0]['samples'][0]['output_w']+=10
        d['traces'][0]['kind']='synthetic_measurement_mutant'
        d['traces'][0]['source_trace']='converter_normal'
    case('power_imbalance', 'Synthetic measurement mutant adds ten watts to real output', corrupt)
    def allzero(d):
        for t in d['traces']:
            t['kind']='synthetic_allzero_mutant'
            for s in t['samples']:
                for k in ('input_w','output_w','loss_w','stored_delta_w'):s[k]=0
    case('allzero_converter', 'A dead binding conserves zero power but violates required active output', allzero)
    case('empty_trace', 'Missing measurements cannot establish conservation', lambda d: d['traces'][0].update(samples=[]))
    def valve(d):
        d['assemblies'].append(dict(id='valve',schema='std_three_way_valve',runtime_nested=False))
        d['requirements'].append(dict(id='valve_seals',subject='valve',schema='std_three_way_valve',type='seal',minimum=3))
        d['failure_queries'].append(dict(id='valve_leak',subject='valve',schema='std_three_way_valve',mechanism='internal_bypass_leak',override=False,override_roles=[]))
    case('second_family', 'Add actual valve family requirements and queries without changing lane code', valve)
    for d in cases:
        ex=expected(d)
        write(ROOT/'fixtures/cases'/f"{d['id']}.json",d)
        write(ROOT/'fixtures/expected'/f"{d['id']}.json",ex)
    # Explicit human-policy anchors test the reference, independently of lanes.
    byid={d['id']:expected(d) for d in cases}
    def verdict(c,sub,rule):return next(x['verdict'] for x in byid[c]['checks'] if x['subject']==sub and x['rule']==rule)
    assert verdict('missing_bearing','pump','required:pump_bearings')=='violated'
    assert verdict('unknown_bearing','pump','required:pump_bearings')=='unknown'
    assert verdict('schema_cycle','std_centrifugal_pump','anatomy_acyclic')=='violated'
    assert byid['profile_override']['answers']['failure_candidates']==[dict(query='seizure',role='shaft')]
    assert byid['independent_power']['answers']['shared_dependencies']==[]
    assert {r['dependency'] for r in byid['real_catalog']['answers']['shared_dependencies']}=={'main_battery','main_power_bus'}
    assert verdict('power_imbalance','converter_normal','power_balance')=='violated'
    assert verdict('allzero_converter','converter_normal','power_balance')=='satisfied'
    assert verdict('allzero_converter','converter_normal','output_bounds')=='violated'
    assert verdict('empty_trace','converter_normal','power_balance')=='unknown'
    assert byid['real_catalog']['answers']['confirmed']==[]
    assert byid['inspected']['answers']['confirmed']==[{k:v for k,v in capture['inspection'][0].items() if k!='status'}]
    write(ROOT/'fixtures/manifest.json',{'contract':'v1.1','cases':[{'id':d['id'],'description':d['_provenance']['description'],'sha256':hashlib.sha256((ROOT/'fixtures/cases'/f"{d['id']}.json").read_bytes()).hexdigest(),'expected_sha256':hashlib.sha256((ROOT/'fixtures/expected'/f"{d['id']}.json").read_bytes()).hexdigest()} for d in cases]})
    print(f'Frozen {len(cases)} cases with independent expectations and mutation anchors.')


if __name__=='__main__':main()
