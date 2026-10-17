:- use_module(rules).
:- begin_tests(dewdrop_rules).

snapshot(json{
    id:unit,complete:json{roles:true},
    types:[json{id:motor,schema:motor_schema},json{id:pump,schema:pump_schema},json{id:bearing,schema:''}],
    schemas:[
        json{id:pump_schema,roles:[json{id:drive,type:motor,quantity:1}],
             failures:[json{mechanism:wear,roles:[drive]}]},
        json{id:motor_schema,roles:[json{id:shaft,type:bearing,quantity:2},json{id:loop,type:pump,quantity:1}],failures:[]}],
    assemblies:[json{id:assembly,schema:pump_schema,runtime_nested:false}],
    requirements:[json{id:bearing,subject:assembly,schema:pump_schema,type:bearing,minimum:1}],
    failure_queries:[json{id:override,subject:assembly,schema:pump_schema,mechanism:wear,override:true,override_roles:[absent]}],
    observations:[json{subject:assembly,role:drive,status:healthy}],
    dependencies:[json{from:left,to:bus,kind:power},json{from:right,to:bus,kind:drive},
                  json{from:bus,to:supply,kind:power},json{from:supply,to:bus,kind:fluid},
                  json{from:bus,to:room,kind:adjacency}],
    dependency_queries:[json{id:both,left:left,right:right}],candidates:[],partial_candidates:[],
    traces:[json{id:good,kind:synthetic,tolerance_w:0.01,samples:[json{time:0,input_w:10,output_w:8,loss_w:1,stored_delta_w:1}]},
            json{id:bad,kind:synthetic,tolerance_w:0.01,samples:[json{time:0,input_w:0,output_w:8,loss_w:1,stored_delta_w:0}]},
            json{id:empty,kind:synthetic,tolerance_w:0.01,samples:[]}]
}).

verdict(D,Subject,Rule,V) :- once((dewdrop_rules:check(D,C), C.subject=Subject,C.rule=Rule,C.verdict=V)).

test(tabled_cycle_terminates) :-
    snapshot(D), findall(T,dewdrop_rules:descendant_type(D,pump_schema,T),Ts),
    sort(Ts,[bearing,motor,pump]),
    verdict(D,pump_schema,anatomy_acyclic,violated),
    verdict(D,assembly,'runtime_nested:pump_schema',violated).
test(typed_dependencies) :-
    snapshot(D), dewdrop_rules:answers(D,A),
    assertion(A.shared_dependencies == [json{dependency:bus,query:both},json{dependency:supply,query:both}]).
test(override_replaces_default) :-
    snapshot(D), dewdrop_rules:answers(D,A),
    assertion(A.failure_candidates == [json{query:override,role:absent}]),
    assertion(A.confirmed == []),
    verdict(D,override,'effective_role:absent',violated).
test(incompleteness_not_violation) :-
    snapshot(D0), D = D0.put(complete,json{roles:false}),
    verdict(D,assembly,'required:bearing',unknown),
    verdict(D,override,'effective_role:absent',unknown).
test(trace_balance) :-
    snapshot(D), verdict(D,good,power_balance,satisfied),
    verdict(D,bad,power_balance,violated), verdict(D,empty,power_balance,unknown).
test(report_complete) :-
    snapshot(D), dewdrop_rules:report(prolog,D,R),
    assertion(R.evaluation.status == complete), assertion(R.checks \== []).
test(balanced_dead_active_output_rejected) :-
    snapshot(D0),
    T=json{id:active,kind:synthetic,tolerance_w:0,output_bounds:json{min:10,max:12},
           samples:[json{time:0,input_w:0,output_w:0,loss_w:0,stored_delta_w:0}]},
    D=D0.put(traces,[T]),
    verdict(D,active,power_balance,satisfied),verdict(D,active,output_bounds,violated).
test(dead_phase_zero_is_valid) :-
    snapshot(D0),
    T=json{id:unpowered,kind:synthetic,tolerance_w:0,output_bounds:json{min:0,max:0},
           samples:[json{time:0,input_w:0,output_w:0,loss_w:0,stored_delta_w:0}]},
    D=D0.put(traces,[T]),
    verdict(D,unpowered,power_balance,satisfied),verdict(D,unpowered,output_bounds,satisfied).
test(bounds_empty_is_unknown) :-
    snapshot(D0),
    T=json{id:empty,kind:synthetic,tolerance_w:0,output_bounds:json{min:0,max:1},samples:[]},
    D=D0.put(traces,[T]),verdict(D,empty,output_bounds,unknown).
test(bounds_optional) :-
    snapshot(D),assertion(\+ verdict(D,good,output_bounds,_)).
test(bounds_reversed_rejected, [throws(error(domain_error(ordered_output_bounds,_),_))]) :-
    snapshot(D0),
    T=json{id:bad,kind:synthetic,tolerance_w:0,output_bounds:json{min:2,max:1},samples:[]},
    D=D0.put(traces,[T]),dewdrop_rules:validate_snapshot(D).
test(bounds_infinite_rejected, [throws(error(domain_error(finite_number,_),_))]) :-
    snapshot(D0),
    T=json{id:bad,kind:synthetic,tolerance_w:0,output_bounds:json{min:0,max:1.0Inf},samples:[]},
    D=D0.put(traces,[T]),dewdrop_rules:validate_snapshot(D).

:- end_tests(dewdrop_rules).
