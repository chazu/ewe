% The same Prolog predicates supply evidence to interchangeable policy objects.
% Logtalk adds interfaces and composition, not a different reasoning engine.
:- protocol(check_policy).
    :- public(checks/2).
    :- mode(checks(+term, -list), one).
:- end_protocol.

:- category(selected_checks, implements(check_policy)).
    :- protected(selected/1).
    checks(Snapshot, Checks) :-
        findall(Check,
            ({dewdrop_rules:check(Snapshot, Check)},
             {get_dict(rule, Check, Rule)}, ::selected(Rule)), Raw),
        sort(Raw, Checks).
:- end_category.

:- object(anatomy_policy, imports(selected_checks)).
    selected(role_ids_unique).
    selected(quantity_positive).
    selected(anatomy_acyclic).
    selected(Rule) :- {atom_concat('required:', _, Rule)}.
:- end_object.

:- object(materialization_policy, imports(selected_checks)).
    selected(Rule) :- {atom_concat('runtime_nested:', _, Rule)}.
:- end_object.

:- object(failure_policy, imports(selected_checks)).
    selected(candidate_role_exists).
    selected(failure_mapping).
    selected(Rule) :- {atom_concat('effective_role:', _, Rule)}.
:- end_object.

:- object(binding_policy, imports(selected_checks)).
    selected(power_balance).
    selected(output_bounds).
:- end_object.

:- object(dewdrop_evaluator).
    :- public([report/2, collect/3, default_policies/1]).

    default_policies([anatomy_policy, materialization_policy, failure_policy, binding_policy]).

    report(Snapshot, Report) :-
        {dewdrop_rules:validate_snapshot(Snapshot)},
        default_policies(Policies), collect(Policies, Snapshot, Checks),
        {dewdrop_rules:checks(Snapshot, Expected)},
        (Checks == Expected -> true
         ; throw(error(incomplete_policy_coverage, report/2))),
        {dewdrop_rules:answers(Snapshot, Answers), get_dict(id, Snapshot, Id)},
        Report = json{case_id:Id, system:logtalk,
            evaluation:json{status:complete}, checks:Checks, answers:Answers}.

    % Custom subsets are deliberately available only as check collections.
    % They cannot be emitted as a complete contract report.
    collect(Policies, Snapshot, Checks) :-
        collect_rows(Policies, Snapshot, Raw), sort(Raw, Checks).

    collect_rows([], _, []).
    collect_rows([Policy|Policies], Snapshot, Rows) :-
        Policy::checks(Snapshot, Here),
        collect_rows(Policies, Snapshot, Rest),
        {append(Here, Rest, Rows)}.
:- end_object.
