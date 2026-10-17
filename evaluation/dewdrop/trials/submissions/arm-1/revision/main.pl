:- use_module(library(http/json)).
:- use_module(library(lists)).
:- initialization(main, main).

main :- catch((json_read_dict(current_input,D), validate(D), audit(D,C),
               json_write_dict(current_output,_{checks:C}),nl), E,
              (print_message(error,E),halt(1))), !.
main :- writeln(user_error,'audit failed'), halt(1).

must(G,M) :- (call(G)->true;throw(error(invalid_input(M),_))).
obj(X) :- must(is_dict(X),object_expected).
arr(X) :- must(is_list(X),array_expected).
str(X) :- must(string(X),string_expected).
num(X) :- must(number(X),number_expected).
bool(X) :- must(memberchk(X,[true,false]),boolean_expected).
field(D,K,P) :- must(get_dict(K,D,V),missing(K)),call(P,V).
positive(X) :- num(X),must(X>0,positive_expected).
opt(D,K,P) :- (get_dict(K,D,V)->call(P,V);true).
strings(X) :- arr(X),maplist(str,X).
validate(D) :- obj(D),field(D,kind,str),
    (D.kind=="trace" -> validate_trace(D)
    ;D.kind=="author" -> validate_author(D)
    ;throw(error(invalid_input(kind),_))).

validate_trace(D) :- field(D,id,str),field(D,runs,arr),
    maplist(validate_run,D.runs),
    findall(I,(member(R,D.runs),I=R.id),Ids),sort(Ids,U),
    length(Ids,N),length(U,N),
    pairs(D.runs,Ps),forall(member(P,Ps),(group(D.runs,P,Rs),validate_group(Rs))).
validate_run(R) :- obj(R),field(R,id,str),field(R,pair,str),
    field(R,dt,positive),field(R,nominal_head,num),field(R,nominal_speed,positive),
    field(R,samples,arr),maplist(validate_sample,R.samples),times(R.samples).
validate_sample(S) :- obj(S),field(S,phase,str),field(S,failed,bool),
    forall(member(K,[t,speed,head,flow,hot,cold,hot_before,cold_before,hot_capacity,cold_capacity,hot_q,cold_q,q,mcp,delta_t,vin,energy_before,energy_after]),field(S,K,num)).
times([]).
times([_]).
times([A,B|Xs]) :- must(A.t<B.t,non_increasing_time),times([B|Xs]).
pairs(Rs,Ps) :- findall(P,(member(R,Rs),P=R.pair),P0),sort(P0,Ps).
group(Rs,P,G) :- findall(R,(member(R,Rs),R.pair==P),G).
validate_group(Rs) :- length(Rs,N),must(N=<2,too_many_pair_runs),
    (Rs=[A,B] -> must(A.nominal_head=:=B.nominal_head,inconsistent_nominal_head);true).
validate_author(D) :- field(D,models,arr),field(D,schemas,arr),field(D,profile,arr),
    maplist(validate_model,D.models),maplist(validate_schema,D.schemas),maplist(validate_profile,D.profile).
validate_model(M) :- obj(M),field(M,id,str),
    forall(member(K,[type,manufacturer,quality_tier,schema,profile]),opt(M,K,str)),
    forall(member(K,[head,flow_rate]),opt(M,K,num)),
    (get_dict(outcomes,M,Os)->arr(Os),maplist(validate_outcome,Os);true).
validate_schema(S) :- obj(S),field(S,id,str),
    (get_dict(roles,S,Rs)->arr(Rs),maplist(validate_role,Rs);true).
validate_role(R) :- validate_part(R),opt(R,quantity,num),opt(R,required,bool).
validate_part(R) :- obj(R),opt(R,id,str),opt(R,type,str).
validate_outcome(O) :- obj(O),opt(O,mechanism,str),opt(O,failed_role,str),
    (get_dict(parts,O,Ps)->arr(Ps),maplist(validate_part,Ps);true).
validate_profile(P) :- obj(P),opt(P,mechanism,str),opt(P,roles,strings),opt(P,weight,num),opt(P,hazard_modifier,num).

check(S,R,V,E,_{subject:S,rule:R,verdict:V,detail:D}) :- format(string(D),'~w: ~w',[S,E]).
truth(G,V) :- (call(G)->V=satisfied;V=violated).
rule(pump_affinity).
rule(heat_balance).
rule(stream_limit).
rule(thermal_energy).
rule(operating_response).
rule(off_response).
rule(failure_response).
audit(D,C) :- D.kind=="trace",!,
    findall(Check,(member(R,D.runs),rule(K),run_check(R,K,V,E),check(R.id,K,V,E,Check)),Cs),
    pairs(D.runs,Ps),findall(Check,(member(P,Ps),group(D.runs,P,Rs),pair_check(Rs,V,E),check(P,dt_agreement,V,E,Check)),PCs),
    append(Cs,PCs,C).
audit(D,C) :- author_checks(D,C).

run_check(R,_,unknown,"samples=[]; at least one observation required") :- R.samples==[],!.
run_check(R,K,V,E) :- memberchk(K,[pump_affinity,heat_balance,stream_limit,thermal_energy]),!,
    findall(M-T,(member(S,R.samples),metric(K,R,S,M,T)),Ms),keysort(Ms,Sorted),
    last(Sorted,Max-E),truth(Max=<0,V).
run_check(R,operating_response,V,E) :-
    findall(P-Max,(member(P,["active","recovery","restored"]),
                  findall(F,(member(S,R.samples),S.phase==P,F=S.flow),Fs),
                  (Fs=[]->Max=missing;max_list(Fs,Max))),States),
    (member(_-M,States),number(M),M=<1.0e-5->V=violated
    ;member(_-missing,States)->V=unknown;V=satisfied),
    format(string(E),'phase maximum flows ~w; each required > 1e-5',[States]).
run_check(R,off_response,V,E) :-
    findall(F,(member(S,R.samples),S.phase=="active",F is abs(S.flow)),As),
    findall(F,(member(S,R.samples),S.phase=="off",S.t>=5.5,F is abs(S.flow)),Os),
    (As=[]->V=unknown,E="active selection empty; active baseline required"
    ;Os=[]->V=unknown,E="off samples at t>=5.5 empty; shutdown observation required"
    ;max_list(As,A),max_list(Os,O),L is 0.1*A,truth((A>0,O=<L),V),
     format(string(E),'active max |flow|=~g, late-off max=~g, required positive baseline and off<=~g',[A,O,L])).
run_check(R,failure_response,V,E) :-
    findall(S,(member(S,R.samples),S.phase=="failed"),Ss),
    (Ss=[]->V=unknown,E="failed phase empty; failed observation required"
    ;findall(M-T,(member(S,Ss),M is max(abs(S.head)-0.001,abs(S.flow)-1.0e-9),
       format(string(T),'failed t=~g head=~g flow=~g; limits |head|<=0.001 and |flow|<=1e-9',[S.t,S.head,S.flow])),Ms),
     keysort(Ms,Sorted),last(Sorted,Max-E),truth(Max=<0,V)).

metric(pump_affinity,R,S,M,T) :-
    (S.failed==true->Expected=0;Expected is 1.5*R.nominal_head*min(S.speed/R.nominal_speed,1.2)**2),
    Err is abs(S.head-Expected),Tol is max(0.001,abs(Expected)*1.0e-6),M is Err-Tol,
    format(string(T),'t=~g head=~g expected=~g error=~g tolerance=~g',[S.t,S.head,Expected,Err,Tol]).
metric(heat_balance,_,S,M,T) :-
    A is abs(S.hot_q+S.cold_q),B is abs(S.q-S.cold_q),C is abs(S.q+S.hot_q),
    M is max(A,max(B,C))-1.0e-6,
    format(string(T),'t=~g hot_q=~g cold_q=~g q=~g; residuals ~g,~g,~g each <=1e-6',[S.t,S.hot_q,S.cold_q,S.q,A,B,C]).
metric(stream_limit,_,S,M,T) :-
    Limit is max(0,S.mcp*S.delta_t),M is max(-1.0e-6-S.q,S.q-Limit-1.0e-6),
    format(string(T),'t=~g q=~g required [-1e-6,~g+1e-6], mcp=~g delta_t=~g',[S.t,S.q,Limit,S.mcp,S.delta_t]).
metric(thermal_energy,R,S,M,T) :-
    A is abs((S.hot-S.hot_before)*S.hot_capacity-S.hot_q*R.dt),
    B is abs((S.cold-S.cold_before)*S.cold_capacity-S.cold_q*R.dt),
    M is max(A,B)-1.0e-5,
    format(string(T),'t=~g dt=~g hot energy residual=~g cold energy residual=~g J; each <=1e-5',[S.t,R.dt,A,B]).
pair_check([_],unknown,"one run observed; two required") :- !.
pair_check([A,B],V,E) :-
    ( (A.samples=[];B.samples=[])->V=unknown,E="pair contains empty sample array; two final observations required"
    ;last(A.samples,X),last(B.samples,Y),
     H is abs(X.hot-Y.hot),C is abs(X.cold-Y.cold),F is abs(X.flow-Y.flow),
     L is max(1.0e-8,0.02*max(abs(X.flow),abs(Y.flow))),
     truth((A.dt=\=B.dt,H=<0.1,C=<0.1,F=<L),V),
     format(string(E),'dt=~g versus ~g; final t=~g/~g hot difference=~g cold difference=~g (<=0.1), flow difference=~g (<=~g)',[A.dt,B.dt,X.t,Y.t,H,C,F,L])).

model("trial_coolant_eco",30000,0.0002).
model("trial_coolant_boost",60000,0.0004).
role("stator","stator").
role("rotor","rotor").
role("bearing_front","bearing").
role("bearing_rear","bearing").
role("containment_shell","housing").
role("impeller","impeller").
role("pump_housing","pressure_vessel").
role("controller_board","pcb").
cause("pump_bearing_wear",["bearing_front","bearing_rear"]).
cause("motor_burnout",["stator"]).
cause("seal_degradation",["containment_shell"]).
cause("impeller_erosion",["impeller"]).
cause("controller_failure",["controller_board"]).
same_set(A,B) :- msort(A,SA),msort(B,SB),SA==SB.
has(D,K,V) :- get_dict(K,D,A),A==V.
near(D,K,V) :- get_dict(K,D,A),number(A),abs(A-V)=<1.0e-9.
one_id(Xs,I,X) :- findall(A,(member(A,Xs),has(A,id,I)),[X]).
model_ok(M,H,F) :-
    has(M,type,"coolant_pump"),has(M,manufacturer,"orbital_systems"),has(M,quality_tier,"standard"),
    has(M,schema,"trial_serviceable_pump"),has(M,profile,"trial_serviceable_failure"),
    near(M,head,H),near(M,flow_rate,F).
roles_ok(Rs) :- length(Rs,8),forall(role(I,T),
    (one_id(Rs,I,R),has(R,type,T),get_dict(quantity,R,Q),Q=:=1,has(R,required,true))).
parts_ok(Ps) :- length(Ps,8),forall(role(I,T),(one_id(Ps,I,P),has(P,type,T))).
profile_ok(Ps) :- length(Ps,5),forall(cause(M,Rs),
    (findall(P,(member(P,Ps),has(P,mechanism,M)),[P]),
     get_dict(roles,P,Actual),same_set(Actual,Rs),
     get_dict(weight,P,W),W=:=1,get_dict(hazard_modifier,P,H),H=:=1)).
outcomes_ok(Os) :- length(Os,5),forall(cause(M,Rs),
    (findall(O,(member(O,Os),has(O,mechanism,M)),[O]),
     get_dict(parts,O,Ps),parts_ok(Ps),get_dict(failed_role,O,F),memberchk(F,Rs))).

author_checks(D,C) :-
    findall(X,(model(I,H,F),
       truth((one_id(D.models,I,M),model_ok(M,H,F)),V),
       findall(M0,(member(M0,D.models),has(M0,id,I)),Observed),
       format(string(E),'required head=~g flow=~g coolant_pump/orbital_systems/standard schema=trial_serviceable_pump profile=trial_serviceable_failure; observed ~w',[H,F,Observed]),
       check(I,model_contract,V,E,X)),Models),
    truth((one_id(D.schemas,"trial_serviceable_pump",S),get_dict(roles,S,Rs),roles_ok(Rs)),SV),
    findall(I-T,role(I,T),Required),
    format(string(SE),'required eight roles ~w each quantity=1 required=true; observed schemas ~w',[Required,D.schemas]),
    check("trial_serviceable_pump",anatomy_contract,SV,SE,SC),
    truth(profile_ok(D.profile),PV),findall(M-R,cause(M,R),Causes),
    format(string(PE),'required five mechanisms ~w with weight=hazard_modifier=1; observed ~w',[Causes,D.profile]),
    check("trial_serviceable_failure",failure_contract,PV,PE,PC),
    findall(X,(model(I,_,_),
       truth((one_id(D.models,I,M),get_dict(outcomes,M,Os),outcomes_ok(Os)),V),
       findall(O,(member(M0,D.models),has(M0,id,I),get_dict(outcomes,M0,O)),Observed),
       format(string(E),'required five unique mechanism outcomes, eight exact role/type pairs, allowed culprit ~w; observed ~w',[Causes,Observed]),
       check(I,materialization_contract,V,E,X)),Outcomes),
    append([Models,[SC,PC],Outcomes],C).
