# Tool references supplied equally to all arms

All paths are in tools.json; invoke the selected native language through your Python transport launcher. Tools are prebuilt. No previous comparison implementations or results are supplied.

## CUE

Use the pinned CLI. A module at submission/cue.mod/module.cue can contain `module: "trial.example/audit@v0"` and `language: version: "v0.18.0"`. Native functions need `@experiment(functions)` before the package clause. Example: `classify: func(ok: bool) -> string: [if ok {"satisfied"}, if !ok {"violated"}][0]`. Read JSON with an input data file and schema that declares `input` or use `encoding/json.Unmarshal` on a quoted string. `cue export ... -e report --out json` emits JSON. Use `math.Abs`, `list.Min`/`list.Max` over nonempty lists, and list comprehensions as appropriate. The supplied function, minimum, maximum, and absolute-value examples have been executed with the pinned CLI. Public CUE API semantics are not automatically Prolog recursion.

## Ewe

Use the prebuilt Ewe CLI. See refs/ewe-engine.md and refs/first-milestone.ewe for syntax. A typical pattern is `object facts { relation sample(id: string, value: _) ... public relation acceptable(id: string) acceptable(?id) if { sample(?id, ?v) entails(?v, cue {residual: >=(-0.001) & <=0.001}) } }` then `ask facts.acceptable(?id) with {work_limit: 2000000, time_limit_ms: 20000}`. Embedded CUE values can compute arithmetic from their own concrete fields. `run --json` emits one JSON object per query. Bindings contain exported CUE syntax; display strings are for humans. Native rule bodies use whole variables, not arbitrary field-selector expressions on logical variables. Finite counting/absence/report assembly may require explicit host bookkeeping; disclose it.

## SWI-Prolog

`library(http/json)` supports `json_read_dict/2` and `json_write_dict/2`. JSON dictionaries use dict access, e.g. `D.runs`; strings may be read as atoms with `value_string_as(atom)` if chosen consistently. `:- table reachable/2.` enables tabling. `:- initialization(main, main).` provides an executable entry point. Invoke `swipl -q -f none -s submission/main.pl -- INPUT`. Explicitly produce unknown for missing observations; do not turn failed proof search into evidence of absence outside complete finite input collections.

## Logtalk on SWI-Prolog

The shell wrapper sets LOGTALKHOME and a capsule-local LOGTALKUSER. The bootstrap path is in tools.json. A source file can define `:- object(auditor).`, `:- public(check/2).`, clauses, and `:- end_object.`. Load via `logtalk_load('submission/auditor')` and call `auditor::check(Input, Output)`. A SWI launcher may handle JSON with library(http/json), load the Logtalk bootstrap using `-f BOOTSTRAP`, and invoke the Logtalk object. Domain predicates should live in your own Logtalk source, not a copied peer Prolog implementation. You may use the installed standard libraries. Setup is already complete; do not initialize ~/logtalk.

## Input and output discipline

Python is available for deterministic JSON transport and file I/O; PyYAML is not required. JSON syntax is valid YAML and can be used for authored .yaml files if desired. Public tests and projection run locally. The native checker must actually execute; do not replace it with a Python oracle. Scripts must run from any cwd by resolving paths relative to their own file. Treat code-generation escaping carefully. Never embed unescaped input as executable source.
