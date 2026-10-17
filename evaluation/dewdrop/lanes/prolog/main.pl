:- use_module(library(http/json)).
:- use_module(rules).
:- initialization(main, main).

main :-
    catch((json_read_dict(current_input, Input, [value_string_as(atom)]),
           (dewdrop_rules:report(prolog,Input,Report) -> true
            ; throw(error(invalid_snapshot,main/0))),
           json_write_dict(current_output,Report,[width(0)]), nl),
          Error, (print_message(error,Error),halt(1))).
