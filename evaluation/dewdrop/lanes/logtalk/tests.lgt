% Native Logtalk checks focus on policy composition rather than duplicating
% the shared solver's Prolog tests. run/0 throws on any failed obligation.
:- object(policy_tests).
    :- public(run/0).

    run :-
        findall(Name, test(Name), Names),
        run_each(Names), length(Names, Count),
        {format('~d native Logtalk policy tests passed~n', [Count])}.

    test(protocol_implemented).
    test(default_policies_preserve_all_checks).
    test(binding_policy_isolated).
    test(empty_trace_is_unknown).
    test(policy_composition_is_idempotent).
    test(incomplete_roles_remain_unknown).
    test(complete_report_identity).
    test(active_output_is_valid).
    test(allzero_active_output_is_violation).
    test(dead_zero_output_is_valid).
    test(empty_output_is_unknown).

    run_each([]).
    run_each([Name|Names]) :-
        (once(check(Name)) -> true ; throw(error(policy_test_failed(Name), run/0))),
        run_each(Names).

    check(protocol_implemented) :-
        dewdrop_evaluator::default_policies(Policies),
        protocol_members(Policies).

    check(default_policies_preserve_all_checks) :-
        snapshot(D), {dewdrop_rules:checks(D, Expected)},
        dewdrop_evaluator::default_policies(Policies),
        dewdrop_evaluator::collect(Policies, D, Actual), Actual == Expected.

    check(binding_policy_isolated) :-
        snapshot(D), binding_policy::checks(D, Checks),
        Checks = [Only], {get_dict(rule, Only, power_balance)}.

    check(empty_trace_is_unknown) :-
        snapshot(D), binding_policy::checks(D, [Only]),
        {get_dict(subject, Only, empty), get_dict(verdict, Only, unknown)}.

    check(policy_composition_is_idempotent) :-
        snapshot(D),
        dewdrop_evaluator::collect([anatomy_policy], D, Once),
        dewdrop_evaluator::collect([anatomy_policy, anatomy_policy], D, Twice),
        Once == Twice.

    check(incomplete_roles_remain_unknown) :-
        snapshot(D), failure_policy::checks(D, Checks),
        {member(Check, Checks), get_dict(rule, Check, candidate_role_exists),
         get_dict(verdict, Check, unknown)}.

    check(complete_report_identity) :-
        snapshot(D), dewdrop_evaluator::report(D, Report),
        {get_dict(system, Report, logtalk), get_dict(case_id, Report, policy_fixture),
         get_dict(evaluation, Report, json{status:complete})}.

    check(active_output_is_valid) :-
        bounded_trace([json{time:0,input_w:10,output_w:8,loss_w:2,stored_delta_w:0}],
                      json{min:7,max:9}, satisfied).
    check(allzero_active_output_is_violation) :-
        bounded_trace([json{time:0,input_w:0,output_w:0,loss_w:0,stored_delta_w:0}],
                      json{min:7,max:9}, violated).
    check(dead_zero_output_is_valid) :-
        bounded_trace([json{time:0,input_w:0,output_w:0,loss_w:0,stored_delta_w:0}],
                      json{min:0,max:0}, satisfied).
    check(empty_output_is_unknown) :-
        bounded_trace([], json{min:7,max:9}, unknown).

    bounded_trace(Samples, Bounds, Verdict) :-
        snapshot(Base),
        Trace = json{id:bounded,kind:synthetic,samples:Samples,
                     tolerance_w:0.01,output_bounds:Bounds},
        {put_dict(traces, Base, [Trace], D)},
        binding_policy::checks(D, Checks),
        {member(Check, Checks), get_dict(rule, Check, output_bounds),
         get_dict(verdict, Check, Verdict)},
        % Also exercise the complete-report coverage guard on the new rule.
        dewdrop_evaluator::report(D, _).

    protocol_members([]).
    protocol_members([Policy|Policies]) :-
        conforms_to_protocol(Policy, check_policy),
        protocol_members(Policies).

    snapshot(json{
        id:policy_fixture, complete:json{roles:false},
        types:[json{id:motor,schema:motor_schema}, json{id:bearing,schema:''}],
        schemas:[
            json{id:pump_schema, roles:[json{id:drive,type:motor,quantity:1}],
                 failures:[json{mechanism:wear,roles:[missing]}]},
            json{id:motor_schema, roles:[json{id:shaft,type:bearing,quantity:2}], failures:[]}],
        assemblies:[json{id:pump,schema:pump_schema,runtime_nested:false}],
        requirements:[json{id:seal,subject:pump,schema:pump_schema,type:seal,minimum:1}],
        failure_queries:[json{id:wear,subject:pump,schema:pump_schema,mechanism:wear,
                             override:false,override_roles:[]}],
        observations:[], dependencies:[], dependency_queries:[],
        candidates:[], partial_candidates:[],
        traces:[json{id:empty,kind:synthetic,samples:[],tolerance_w:0.01}]
    }).
:- end_object.
