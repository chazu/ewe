:- object(auditor).
:- public(check/2).

get(D,K,V) :- {get_dict(K,D,V)}.
optional(D,K,V) :- (get(D,K,W) -> V=W ; V=[]).
mem(X,[X|_]).
mem(X,[_|Xs]) :- mem(X,Xs).
len([],0).
len([_|Xs],N) :- len(Xs,M), N is M+1.
last([X],X).
last([_|Xs],X) :- last(Xs,X).
same_set(A,B) :- {msort(A,SA),msort(B,SB)}, SA==SB.
record(S,R,V,E,C) :-
    {format(atom(D),'~w: ~w',[S,E]),dict_create(C,check,[subject-S,rule-R,verdict-V,detail-D])}.
decision(Goal,satisfied) :- call(Goal), !.
decision(_,violated).

check(D,C) :-
    get(D,kind,K),
    (K==trace -> get(D,runs,Rs), valid_runs(Rs), pairs(Rs,Ps), valid_pairs(Ps,Rs),
       findall(X,(mem(R,Rs),run_rule(R,Rule,V,E),get(R,id,Id),record(Id,Rule,V,E,X)),RC),
       findall(X,(mem(P,Ps),pair_check(P,Rs,V,E),record(P,dt_agreement,V,E,X)),PC),
       {append(RC,PC,C)}
    ; K==author -> author(D,C)
    ; throw(error(invalid_kind,K))).

valid_runs([]).
valid_runs([R|Rs]) :-
    get(R,dt,D),get(R,nominal_speed,N),
    (D>0,N>0 -> true ; throw(error(nonpositive_run_parameter,R))),
    get(R,samples,S), times(S),valid_runs(Rs).
times([]).
times([_]).
times([A,B|Xs]) :-
    get(A,t,T),get(B,t,U),
    (U>T -> times([B|Xs]); throw(error(nonincreasing_time,T-U))).
pairs(Rs,Ps) :- findall(P,(mem(R,Rs),get(R,pair,P)),P0), {sort(P0,Ps)}.
group(P,Rs,G) :- findall(R,(mem(R,Rs),get(R,pair,P)),G).
valid_pairs([],_).
valid_pairs([P|Ps],Rs) :-
    group(P,Rs,G),len(G,N),
    (N>2 -> throw(error(too_many_pair_runs,P)); true),
    findall(H,(mem(R,G),get(R,nominal_head,H)),Hs),
    (same_numbers(Hs) -> true ; throw(error(inconsistent_nominal_head,P))),
    valid_pairs(Ps,Rs).
same_numbers([]).
same_numbers([_]).
same_numbers([A,B|Xs]) :- A=:=B,same_numbers([B|Xs]).

rule(pump_affinity). rule(heat_balance). rule(stream_limit). rule(thermal_energy).
rule(operating_response). rule(off_response). rule(failure_response).
run_rule(R,Rule,V,E) :-
    rule(Rule),get(R,samples,S),
    (S=[] -> V=unknown,E=observed_samples(0,required(nonempty))
    ; sample_rule(Rule) -> check_samples(Rule,R,S,V,E)
    ; Rule==operating_response -> operating(S,V,E)
    ; Rule==off_response -> off(S,V,E)
    ; Rule==failure_response -> failure(S,V,E)).
sample_rule(pump_affinity). sample_rule(heat_balance).
sample_rule(stream_limit). sample_rule(thermal_energy).
check_samples(Rule,R,S,violated,E) :-
    mem(X,S), metric(Rule,R,X,Good,E), Good==false, !.
check_samples(Rule,R,[X|Xs],satisfied,every_sample_passed(count(N),witness(E))) :-
    len([X|Xs],N),metric(Rule,R,X,_,E).
truth(Goal,true) :- call(Goal),!.
truth(_,false).

metric(pump_affinity,R,S,Good,head_at(T,observed(H),expected(E),tolerance(Tol))) :-
    get(R,nominal_head,NH),get(R,nominal_speed,NS),
    get(S,speed,Speed),get(S,failed,F),get(S,head,H),get(S,t,T),
    (F==true -> E=0 ; Ratio is min(Speed/NS,1.2), E is 1.5*NH*Ratio*Ratio),
    Tol is max(0.001,abs(E)*1.0e-6),Err is abs(H-E),truth(Err=<Tol,Good).
metric(heat_balance,_,S,Good,heat_at(T,residuals(A,B,C),required_abs_le(1.0e-6))) :-
    get(S,q,Q),get(S,hot_q,H),get(S,cold_q,Cold),get(S,t,T),
    A is H+Cold,B is Q-Cold,C is Q+H,
    truth((abs(A)=<1.0e-6,abs(B)=<1.0e-6,abs(C)=<1.0e-6),Good).
metric(stream_limit,_,S,Good,stream_at(T,observed(Q),bounds(-1.0e-6,Upper))) :-
    get(S,q,Q),get(S,mcp,M),get(S,delta_t,D),get(S,t,T),
    Upper is max(0,M*D)+1.0e-6,
    truth((Q>= -1.0e-6,Q=<Upper),Good).
metric(thermal_energy,R,S,Good,energy_at(T,hot_residual(H),cold_residual(C),required_abs_le(1.0e-5))) :-
    get(R,dt,Dt),get(S,t,T),
    get(S,hot,HA),get(S,hot_before,HB),get(S,hot_capacity,HC),get(S,hot_q,HQ),
    get(S,cold,CA),get(S,cold_before,CB),get(S,cold_capacity,CC),get(S,cold_q,CQ),
    H is (HA-HB)*HC-HQ*Dt,C is (CA-CB)*CC-CQ*Dt,
    truth((abs(H)=<1.0e-5,abs(C)=<1.0e-5),Good).
phase(S,P,L) :- findall(X,(mem(X,S),get(X,phase,P)),L).
flowing(S) :- mem(X,S),get(X,flow,F),F>1.0e-5,!.
operating(S,violated,phase(P,observed_no_flow_above(1.0e-5))) :-
    mem(P,[active,recovery,restored]),phase(S,P,L),L\=[],\+flowing(L),!.
operating(S,unknown,missing_phase(P)) :-
    mem(P,[active,recovery,restored]),phase(S,P,[]),!.
operating(S,satisfied,phase_flow_witnesses(W)) :-
    findall(P-F,(mem(P,[active,recovery,restored]),phase(S,P,L),mem(X,L),get(X,flow,F),F>1.0e-5),W).
absflows(S,F) :- findall(A,(mem(X,S),get(X,flow,V),A is abs(V)),F).
maximum([X|Xs],M) :- maximum(Xs,X,M).
maximum([],M,M).
maximum([X|Xs],A,M) :- B is max(X,A),maximum(Xs,B,M).
off(S,V,E) :-
    phase(S,active,A),
    findall(X,(mem(X,S),get(X,phase,off),get(X,t,T),T>=5.5),O),
    (A=[] -> V=unknown,E=missing_active_baseline
    ; O=[] -> V=unknown,E=missing_off_samples_at_or_after(5.5)
    ; absflows(A,AF),absflows(O,OF),maximum(AF,AM),maximum(OF,OM),Limit is 0.1*AM,
      E=off_flow(observed_max(OM),active_max(AM),required_max(Limit),baseline_required_positive),
      decision((AM>0,OM=<Limit),V)).
failure(S,V,E) :-
    phase(S,failed,F),
    (F=[] -> V=unknown,E=missing_failed_phase
    ; mem(X,F),get(X,head,H),get(X,flow,Flow),(abs(H)>0.001;abs(Flow)>1.0e-9) ->
       V=violated,get(X,t,T),E=failed_at(T,head(H),flow(Flow),limits(0.001,1.0e-9))
    ; V=satisfied,len(F,N),E=failed_samples(N,all_head_abs_le(0.001),all_flow_abs_le(1.0e-9))).

pair_check(P,Rs,V,E) :-
    group(P,Rs,G),
    (G=[A,B] ->
      get(A,samples,AS),get(B,samples,BS),
      ( (AS=[];BS=[]) -> V=unknown,E=missing_final_samples
      ; get(A,dt,DA),get(B,dt,DB),
        last(AS,AF),last(BS,BF),
        get(AF,hot,AH),get(BF,hot,BH),get(AF,cold,AC),get(BF,cold,BC),
        get(AF,flow,AX),get(BF,flow,BX),
        HD is abs(AH-BH),CD is abs(AC-BC),FD is abs(AX-BX),FT is max(1.0e-8,0.02*max(abs(AX),abs(BX))),
        E=final_agreement(dt(DA,DB),hot_difference(HD),cold_difference(CD),temperature_limit(0.1),flow_difference(FD),flow_limit(FT)),
        decision((DA=\=DB,HD=<0.1,CD=<0.1,FD=<FT),V))
    ; len(G,N),V=unknown,E=observed_runs(N,required(2))).

expected_model(trial_coolant_eco,30000,0.0002).
expected_model(trial_coolant_boost,60000,0.0004).
roles([stator-stator,rotor-rotor,bearing_front-bearing,bearing_rear-bearing,containment_shell-housing,impeller-impeller,pump_housing-pressure_vessel,controller_board-pcb]).
cause(pump_bearing_wear,[bearing_front,bearing_rear]).
cause(motor_burnout,[stator]).
cause(seal_degradation,[containment_shell]).
cause(impeller_erosion,[impeller]).
cause(controller_failure,[controller_board]).
named(L,Id,M) :- findall(X,(mem(X,L),get(X,id,Id)),[M]).
model_ok(M,H,F) :-
    get(M,type,coolant_pump),get(M,manufacturer,orbital_systems),get(M,quality_tier,standard),
    get(M,schema,trial_serviceable_pump),get(M,profile,trial_serviceable_failure),
    get(M,head,AH),number(AH),abs(AH-H)=<1.0e-9,
    get(M,flow_rate,AF),number(AF),abs(AF-F)=<1.0e-9.
parts_ok(P) :-
    len(P,8), findall(Id-Type,(mem(X,P),get(X,id,Id),get(X,type,Type)),Pairs),
    roles(Expected),same_set(Pairs,Expected).
schema_ok(S) :-
    get(S,roles,R),parts_ok(R),
    \+ (mem(X,R),\+ (get(X,quantity,Q),number(Q),Q=:=1,get(X,required,true))).
profile_ok(P) :-
    len(P,5),findall(M,cause(M,_),Expected),
    findall(M,(mem(X,P),get(X,mechanism,M)),Observed),same_set(Observed,Expected),
    \+ (mem(X,P),\+profile_entry_ok(X)).
profile_entry_ok(X) :-
    get(X,mechanism,M),cause(M,Expected),get(X,roles,R),same_set(R,Expected),
    get(X,weight,W),number(W),W=:=1,get(X,hazard_modifier,H),number(H),H=:=1.
material_ok(M) :-
    get(M,outcomes,O),len(O,5),
    findall(Me,cause(Me,_),Expected),
    findall(Me,(mem(X,O),get(X,mechanism,Me)),Observed),same_set(Observed,Expected),
    \+ (mem(X,O),\+ outcome_ok(X)).
outcome_ok(X) :-
    get(X,mechanism,Me),cause(Me,C),get(X,failed_role,F),mem(F,C),
    get(X,parts,P),parts_ok(P).
author(D,C) :-
    optional(D,models,Models),optional(D,schemas,Schemas),optional(D,profile,Profile),
    findall(X,(expected_model(Id,H,F),
       decision((named(Models,Id,M),model_ok(M,H,F)),V),
       findall(A,(mem(A,Models),get(A,id,Id)),Obs),
       record(Id,model_contract,V,model_observed(Obs,required(head(H),flow_rate(F),coolant_pump,orbital_systems,standard,trial_serviceable_pump,trial_serviceable_failure)),X)),MC),
    findall(X,(expected_model(Id,_,_),
       decision((named(Models,Id,M),material_ok(M)),V),
       findall(O,(mem(A,Models),get(A,id,Id),get(A,outcomes,O)),Obs),
       record(Id,materialization_contract,V,outcomes_observed(Obs,required_five_mechanisms_eight_roles_and_allowed_culprit),X)),OC),
    decision((named(Schemas,trial_serviceable_pump,S),schema_ok(S)),SV),
    record(trial_serviceable_pump,anatomy_contract,SV,schemas_observed(Schemas,required_eight_unique_roles_quantity_one_required_true),SC),
    decision(profile_ok(Profile),PV),
    record(trial_serviceable_failure,failure_contract,PV,profile_observed(Profile,required_five_exact_mechanisms_candidates_unit_weights_and_hazards),PC),
    {append(MC,OC,A),append(A,[SC,PC],C)}.
:- end_object.
