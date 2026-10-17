:- module(dewdrop_rules, [
    validate_snapshot/1, checks/2, answers/2, report/3,
    check/2, descendant_type/3, schema_reaches/3, depends_on/3,
    effective_roles/3
]).

:- use_module(library(error)).
:- use_module(library(lists)).
:- table descendant_type/3, schema_reaches/3, depends_on/3.

% Snapshots are immutable values, including the completeness declaration.
% Tables are scoped by that value; no dynamic global fact store is used.
schema(D, Id, S) :- member(S, D.schemas), Id = S.id.
role(D, Schema, R) :- schema(D, Schema, S), member(R, S.roles).
nested_schema(D, From, To) :-
    role(D, From, R), member(T, D.types), T.id = R.type,
    To = T.schema, To \== ''.

schema_reaches(D, From, To) :- nested_schema(D, From, To).
schema_reaches(D, From, To) :-
    nested_schema(D, From, Next), schema_reaches(D, Next, To).

descendant_type(D, Schema, Type) :- role(D, Schema, R), Type = R.type.
descendant_type(D, Schema, Type) :-
    nested_schema(D, Schema, Next), descendant_type(D, Next, Type).

dependency_edge(D, From, To) :-
    member(E, D.dependencies), memberchk(E.kind, [power, drive, fluid]),
    From = E.from, To = E.to.
depends_on(D, From, To) :- dependency_edge(D, From, To).
depends_on(D, From, To) :-
    dependency_edge(D, From, Next), depends_on(D, Next, To).

effective_roles(_, Q, Roles) :- Q.override == true, !, Roles = Q.override_roles.
effective_roles(D, Q, Roles) :-
    findall(Role, (schema(D, Q.schema, S), member(F, S.failures),
                  F.mechanism = Q.mechanism, member(Role, F.roles)), Roles).

presence_verdict(D, Schema, Role, Verdict) :-
    ( role(D, Schema, R), R.id = Role -> Verdict = satisfied
    ; D.complete.roles == true -> Verdict = violated
    ; Verdict = unknown
    ).
truth_verdict(true, satisfied).
truth_verdict(false, violated).
boolean(Goal, Bool) :- (call(Goal) -> Bool = true ; Bool = false).
detail(Format, Args, Text) :- format(atom(Text), Format, Args).
row(Subject, Rule, Verdict, Detail,
    json{subject:Subject, rule:Rule, verdict:Verdict, detail:Detail}).

check(D, C) :-
    member(S, D.schemas), findall(Id, (member(R, S.roles), Id = R.id), Ids),
    sort(Ids, Unique), length(Ids, N), length(Unique, U),
    boolean(N =:= U, OK), truth_verdict(OK, Verdict),
    detail('schema ~w has ~d role rows and ~d distinct role IDs', [S.id,N,U], Detail),
    row(S.id, role_ids_unique, Verdict, Detail, C).
check(D, C) :-
    member(S, D.schemas), member(R, S.roles),
    atomic_list_concat([S.id,R.id], '/', Subject),
    boolean(R.quantity > 0, OK), truth_verdict(OK, Verdict),
    detail('role ~w quantity is ~w', [Subject,R.quantity], Detail),
    row(Subject, quantity_positive, Verdict, Detail, C).
check(D, C) :-
    member(S, D.schemas), member(F, S.failures), member(Role, F.roles),
    presence_verdict(D, S.id, Role, Verdict),
    atomic_list_concat([S.id,F.mechanism,Role], '/', Subject),
    detail('candidate ~w in schema ~w; roles complete=~w',
           [Role,S.id,D.complete.roles], Detail),
    row(Subject, candidate_role_exists, Verdict, Detail, C).
check(D, C) :-
    member(Q, D.requirements),
    findall(N, (role(D,Q.schema,R), R.type = Q.type, N = R.quantity), Counts),
    sum_list(Counts, Count),
    ( Count >= Q.minimum -> Verdict = satisfied
    ; D.complete.roles == true -> Verdict = violated
    ; Verdict = unknown
    ),
    atom_concat('required:', Q.id, Rule),
    detail('schema ~w has quantity ~w of type ~w; minimum ~w; roles complete=~w',
           [Q.schema,Count,Q.type,Q.minimum,D.complete.roles], Detail),
    row(Q.subject, Rule, Verdict, Detail, C).
check(D, C) :-
    member(A, D.assemblies), schema_reaches(D, A.schema, Nested),
    atom_concat('runtime_nested:', Nested, Rule),
    truth_verdict(A.runtime_nested, Verdict),
    detail('assembly ~w schema ~w reaches nested schema ~w; runtime_nested=~w',
           [A.id,A.schema,Nested,A.runtime_nested], Detail),
    row(A.id, Rule, Verdict, Detail, C).
check(D, C) :-
    member(S, D.schemas),
    ( schema_reaches(D,S.id,S.id) -> Verdict = violated ; Verdict = satisfied ),
    detail('schema ~w self-reachability is ~w under acyclic-anatomy policy',
           [S.id,Verdict], Detail),
    row(S.id, anatomy_acyclic, Verdict, Detail, C).
check(D, C) :-
    member(Q, D.failure_queries), effective_roles(D,Q,Roles), length(Roles,N),
    boolean(N > 0, OK), truth_verdict(OK, Verdict),
    detail('failure ~w schema ~w mechanism ~w override=~w has ~d effective candidates',
           [Q.id,Q.schema,Q.mechanism,Q.override,N], Detail),
    row(Q.id, failure_mapping, Verdict, Detail, C).
check(D, C) :-
    member(Q, D.failure_queries), Q.override == true, member(Role,Q.override_roles),
    presence_verdict(D, Q.schema, Role, Verdict),
    atom_concat('effective_role:',Role,Rule),
    detail('override candidate ~w in schema ~w; roles complete=~w',
           [Role,Q.schema,D.complete.roles], Detail),
    row(Q.id, Rule, Verdict, Detail, C).
check(D, C) :-
    member(T,D.traces), trace_verdict(T,Verdict,Detail),
    row(T.id,power_balance,Verdict,Detail,C).
check(D, C) :-
    member(T,D.traces), get_dict(output_bounds,T,Bounds),
    output_bounds_verdict(T,Bounds,Verdict,Detail),
    row(T.id,output_bounds,Verdict,Detail,C).

output_bounds_verdict(T, _, unknown, Detail) :- T.samples == [], !,
    detail('trace ~w has no samples for output bounds', [T.id], Detail).
output_bounds_verdict(T, Bounds, Verdict, Detail) :-
    findall(Output, (member(S,T.samples),Output=S.output_w), Outputs),
    min_list(Outputs,Minimum), max_list(Outputs,Maximum),
    boolean((Minimum >= Bounds.min, Maximum =< Bounds.max), OK),
    truth_verdict(OK,Verdict),
    detail('trace ~w observed output range [~w,~w] W; required [~w,~w] W',
           [T.id,Minimum,Maximum,Bounds.min,Bounds.max], Detail).

trace_verdict(T, unknown, Detail) :- T.samples == [], !,
    detail('trace ~w has no samples', [T.id], Detail).
trace_verdict(T, Verdict, Detail) :-
    findall(Residual, (member(S,T.samples),
                      Residual is abs(S.input_w-S.output_w-S.loss_w-S.stored_delta_w)),
            Residuals),
    max_list(Residuals, Maximum),
    boolean(Maximum =< T.tolerance_w, OK), truth_verdict(OK,Verdict),
    detail('trace ~w maximum absolute residual ~w W; tolerance ~w W',
           [T.id,Maximum,T.tolerance_w], Detail).

checks(D, Checks) :- findall(C,check(D,C),Raw), sort(Raw,Checks).
answers(D, Answers) :-
    findall(json{schema:Schema,type:T},
            (member(S,D.schemas),Schema=S.id,descendant_type(D,Schema,T)), Desc0), sort(Desc0,Desc),
    findall(json{query:Query,dependency:Node},
            (member(Q,D.dependency_queries),Query=Q.id,depends_on(D,Q.left,Node),
             depends_on(D,Q.right,Node)), Shared0), sort(Shared0,Shared),
    findall(json{query:Query,role:Role},
            (member(Q,D.failure_queries),Query=Q.id,effective_roles(D,Q,Roles),member(Role,Roles)),
            Candidates0), sort(Candidates0,Candidates),
    findall(json{subject:Subject,role:Role},
            (member(O,D.observations),O.status == failed,Subject=O.subject,Role=O.role), Confirmed0), sort(Confirmed0,Confirmed),
    sort(D.partial_candidates, Partial),
    Answers = json{descendants:Desc,shared_dependencies:Shared,
                failure_candidates:Candidates,confirmed:Confirmed,partial_candidates:Partial}.

report(System, D, Report) :-
    validate_snapshot(D), checks(D,Checks), answers(D,Answers),
    Report = json{case_id:D.id,system:System,evaluation:json{status:complete},
               checks:Checks,answers:Answers}.

% Reject malformed projections before querying. JSON strings are atoms in this
% adapter. Finite-number rejection also happens in the Python transport, before
% json_read_dict can interpret non-standard JSON tokens.
validate_snapshot(D) :-
    must_be(dict,D), atom_field(D,id), must_be(dict,D.complete), bool_field(D.complete,roles),
    list_field(D,types,valid_type), list_field(D,schemas,valid_schema),
    list_field(D,assemblies,valid_assembly), list_field(D,requirements,valid_requirement),
    list_field(D,failure_queries,valid_failure_query), list_field(D,observations,valid_observation),
    list_field(D,dependencies,valid_dependency), list_field(D,dependency_queries,valid_dependency_query),
    list_field(D,candidates,valid_candidate), list_field(D,traces,valid_trace),
    list_field(D,partial_candidates,valid_partial).
atom_field(D,K) :- get_dict(K,D,V), must_be(atom,V).
number_field(D,K) :- get_dict(K,D,V), must_be(number,V),
    (float(V), float_class(V,Class), memberchk(Class,[infinite,nan])
    -> domain_error(finite_number,V) ; true).
bool_field(D,K) :- get_dict(K,D,V), (memberchk(V,[true,false]) -> true ; domain_error(boolean,V)).
list_field(D,K,Pred) :- get_dict(K,D,V), must_be(list,V), maplist(Pred,V).
valid_type(T) :- atom_field(T,id), atom_field(T,schema).
valid_role(R) :- atom_field(R,id), atom_field(R,type), number_field(R,quantity).
valid_failure(F) :- atom_field(F,mechanism), list_field(F,roles,must_be(atom)).
valid_schema(S) :- atom_field(S,id), list_field(S,roles,valid_role), list_field(S,failures,valid_failure).
valid_assembly(A) :- atom_field(A,id), atom_field(A,schema), bool_field(A,runtime_nested).
valid_requirement(Q) :- atom_field(Q,id), atom_field(Q,subject), atom_field(Q,schema),
    atom_field(Q,type), number_field(Q,minimum).
valid_failure_query(Q) :- atom_field(Q,id), atom_field(Q,subject), atom_field(Q,schema),
    atom_field(Q,mechanism), bool_field(Q,override), list_field(Q,override_roles,must_be(atom)).
valid_observation(O) :- atom_field(O,subject), atom_field(O,role), atom_field(O,status).
valid_dependency(E) :- atom_field(E,from), atom_field(E,to), atom_field(E,kind).
valid_dependency_query(Q) :- atom_field(Q,id), atom_field(Q,left), atom_field(Q,right).
valid_candidate(C) :- atom_field(C,id), atom_field(C,actual), atom_field(C,required).
valid_partial(C) :- atom_field(C,id), bool_field(C,compatible), bool_field(C,established), atom_field(C,residual).
valid_trace(T) :- atom_field(T,id), atom_field(T,kind), number_field(T,tolerance_w),
    (T.tolerance_w >= 0 -> true ; domain_error(nonnegative_tolerance,T.tolerance_w)),
    (get_dict(output_bounds,T,Bounds) -> valid_output_bounds(Bounds) ; true),
    list_field(T,samples,valid_sample).
valid_output_bounds(Bounds) :- must_be(dict,Bounds),
    number_field(Bounds,min), number_field(Bounds,max),
    (Bounds.min =< Bounds.max -> true ; domain_error(ordered_output_bounds,Bounds)).
valid_sample(S) :- maplist(number_field(S), [time,input_w,output_w,loss_w,stored_delta_w]).
