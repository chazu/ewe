# Ewe syntax parsing

`Parse(filename, source)` parses supplied bytes into `internal/syntax.File`. It performs no file I/O, module loading, reference resolution, or evaluation. The filename is used for diagnostics. Parsing returns a complete AST or the first error; it does not return a usable partial program.

The initial grammar covers the [milestone example](../../lang-examples/first-milestone.ewe):

```text
file       = { declaration separator }
declaration = import | protocol | object | query
import     = "use" "cue" string "as" name
protocol   = "protocol" name "{" { relation separator } "}"
object     = "object" name [ parameters ] [ "implements" name { "," name } ]
             "{" { member separator } "}"
member     = relation | facts | clause
relation   = [ "public" ] "relation" name parameters
parameters = "(" [ parameter { "," parameter } [ "," ] ] ")"
parameter  = name ":" cueExpression
facts      = "facts" cueExpression
clause     = goal [ "if" "{" { goal separator } "}" ]
query      = "ask" goal [ "with" cueStructExpression ]
goal       = name arguments | receiver "." name arguments
receiver   = name [ arguments ]
arguments  = "(" [ term { "," term } [ "," ] ] ")"
term       = "?" name | "cue" cueStructExpression | cueExpression
```

Newlines, commas, and semicolons separate Ewe statements. A final separator before a closing brace or EOF is optional. Argument and parameter lists accept CUE's inserted newline commas as well as explicit commas and trailing commas. Names use CUE identifier tokens; keywords introduce Ewe constructs in their respective grammar positions. A `cue` marker must introduce a struct expression. Query options likewise begin with a struct expression.

Ewe owns declarations, logical variables, goals, object receivers, and query structure. Every value or constraint expression, including simple literals and identifiers, is handed to the public `cue/parser.ParseExpr` API. Embedded expressions retain their public `cue/ast.Expr` and exact source text. The public `cue/scanner` API identifies fragment boundaries, including nested delimiters, raw and multiline strings, and nested interpolation. CUE comments inside expressions are preserved in the delegated AST; the complete Ewe source retains outer comments as well.

Logical variables are whole Ewe arguments. `cue {value: ?x}` is deliberately unsupported; adding variables inside CUE expressions requires a binding design. Imported names, object arguments, parameter constraints, and protocol names remain unresolved syntax. Their existence, meaning, conformance, and visibility are checked by a future resolution phase. Built-in goal names such as `entails`, `refine`, `field`, and `less` are parsed as ordinary goals. A member that starts with `facts` and is not followed by `(` is a fact source, and the rest of the statement is its CUE expression. `facts(...)` parses as a goal, which resolution rejects because `facts` is a reserved relation name.

Ewe spans use half-open byte offsets and one-based lines and byte columns in the original file. CUE AST positions are relative to the stored fragment text. Add the fragment's starting byte offset to a CUE position's offset to locate it in the Ewe source. Displayed CUE parser diagnostics are mapped this way; their underlying CUE error is retained through `Error.Unwrap`.

Only public CUE packages are imported. CUE's own transitive use of its internal packages does not expose them to Ewe.

Run focused tests with `go test ./internal/...`. The suite parses the entire milestone file and covers expression boundaries, delegated precedence, unresolved references, original source spans, diagnostic locations, and malformed or unterminated input. `FuzzParse` checks arbitrary input for crashes.
