:- use_module(library(http/json)).
:- initialization(main, main).
main :-
    catch(run, E, (print_message(error,E),halt(1))).
run :-
    current_prolog_flag(argv,[Input,Rules]),
    set_logtalk_flag(report,off),
    set_logtalk_flag(scratch_directory,'scratch/'),
    logtalk_load(Rules),
    setup_call_cleanup(open(Input,read,S),json_read_dict(S,D,[value_string_as(atom)]),close(S)),
    (auditor::check(D,Checks) -> json_write_dict(current_output,_{checks:Checks},[width(0)]),nl ; throw(error(audit_failed,_))).
