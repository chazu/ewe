A proposed foundation for a more principled PUDL Unified Data Layer, building on the Swamp Club and PUDL direction. Keep CUE as the language of descriptions and constraints; add a small companion language for relations, contextual reasoning, and queries. The same descriptions should support configuration, observations, policy, and eventually process analysis and control.

Status: design sketch, 3 October 2026. Syntax is illustrative; language name and evaluation algorithm remain open.

## Division of responsibilities

CUE owns values, types, records, lists, references, conjunction, disjunction, defaults, and partial descriptions. The companion imports CUE definitions and embeds CUE expressions without redefining their semantics.

The companion owns logical variables, facts, rules, objects, protocols, queries, and explanations. CUE constrains each answer; the relational engine manages bindings and alternative derivations. Logical variables are distinct from CUE references.

Descriptions answer “what is possible?” Relations answer “what is connected?” Objects answer “which knowledge and interpretation apply?”

## Core primitives

| Primitive | Role |
| - | - |
| CUE import and expression | Reuse schemas, values, and incomplete constraints |
| Logical variable | Share an unknown across goals |
| Relation declaration | Name a relationship with CUE constraints on arguments |
| Fact | Assert a relationship within an object |
| Fact source | Load an object's facts from CUE data in the import snapshot |
| Rule | Derive one conclusion from a conjunction of goals |
| Alternative clauses | Provide multiple derivations of a relation |
| Unification | Combine compatible descriptions and bind variables |
| Entailment test | Check whether existing information establishes a constraint |
| Field projection | Bind a field of a description without selecting defaults |
| Ordering test | Compare concrete scalars with CUE's `<` |
| Object | Encapsulate a reasoning context |
| Protocol and conformance | Declare and check an object's public relational interface |
| Visibility | Public interface relations; private helpers |
| Immutable object parameters | Supply descriptions, snapshots, or object dependencies |
| Object-directed goal | Ask a particular object to establish a relation |
| Query | Return bindings and remaining constraints |

Rules use a positive Horn-style form: one conclusion follows when all body goals hold. Multiple clauses provide alternatives. Compatibility is successful unification; delegation is a forwarding rule; interface inspection uses declaration metadata.

## Illustrative syntax

Existing CUE remains ordinary CUE:

```cue
package infra

#Service: {
    name: string
    environment: "dev" | "production"
    replicas: int & >=1
}

#Production: #Service & {
    environment: "production"
    replicas: >=2
}
```

The companion adds interfaces and scoped reasoning:

```text
use cue "./infra" as infra

protocol Inventory {
    relation service(id: string, description: infra.#Service)
    relation runs_on(service: string, host: string)
}

object observed implements Inventory {
    service("billing", cue {
        name: "billing"
        environment: "production"
        replicas: 3
    })
    runs_on("billing", "node-7")
}

object placement(source: Inventory) {
    public relation production_host(host: string)

    production_host(?host) if {
        source.service(?id, ?description)
        entails(?description, infra.#Production)
        source.runs_on(?id, ?host)
    }
}

ask placement(observed).production_host(?host)
// host: "node-7"
```

Parameterized objects let the same policy operate on observed or planned inventories. Protocols specify available questions, while CUE specifies admissible descriptions. Conformance initially checks declared interfaces and argument constraints, not completeness or semantic correctness.

## Query semantics and evidence

Keep compatibility, entailment, and refinement distinct. A description with an unknown environment may be compatible with production without establishing that it is production. Solving for an approved deployment may reveal that approval is required; it must not create evidence that approval occurred.

Answers retain incomplete CUE values and supporting facts, rules, and constraint operations. Distinguish answers, completed searches with no answer, constraint conflicts, and incomplete evaluation. A failed branch can coexist with successful alternatives. No answer does not establish falsity under incomplete knowledge.

Keep observations, inferences, requirements, and proposals distinguishable by context and provenance. Desired state is not observed state.

## MVP evaluation contract

The MVP prioritizes bounded, inspectable reasoning rather than a proof of totality:

- Evaluate against immutable snapshots.

- Restrict recursive rules from creating fresh objects or increasingly nested values.

- Keep arbitrary I/O outside rule evaluation.

- Apply an evaluation budget and support cancellation.

- Return incomplete evaluation when a limit is reached.

- Use tabling to reuse goals and answers and handle recurring paths; tabling alone does not guarantee termination.

Budget accounting must cover expensive constraint operations and external boundaries, not only rule steps. Exact recursion restrictions and CUE entailment behavior, including defaults and field constraints, require specification.

## Deferred features and direction

Defer negation, inheritance, categories, mutable facts, meta-programming, message interception, controllers, temporal operators, and pattern discovery.

Later, explicit transitions can produce successive immutable snapshots. A codata-style interface can expose ongoing observations and decisions while individual steps remain bounded. Generalization or anti-unification can propose patterns, with separate evidence and revision mechanisms.

The initial milestone is a small relational language over CUE values, with protocols, contextual queries, reusable objects, and explanations. Control and discovery should build on this foundation rather than alter its meaning.
