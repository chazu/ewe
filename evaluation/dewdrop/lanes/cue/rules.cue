@experiment(functions)

package audit

import (
	"encoding/json"
	"list"
	"math"
)

// RC-native functions centralize completeness and numeric policy.
#Verdict: func(ok: bool, complete: bool) -> string: [
	if ok {"satisfied"},
	if !ok && complete {"violated"},
	if !ok && !complete {"unknown"},
][0]
#Residual: func(s: {input_w: number, output_w: number, loss_w: number, stored_delta_w: number, ...}) -> number: s.input_w - s.output_w - s.loss_w - s.stored_delta_w

input: {
	id!: string
	complete!: roles!: bool
	types!: [...{id!: string, schema!: string}]
	schemas!: [...{
		id!:       string
		roles!:    [...{id!: string, type!: string, quantity!: int}]
		failures!: [...{mechanism!: string, roles!: [...string]}]
	}]
	assemblies!:         [...{id!: string, schema!: string, runtime_nested!: bool}]
	requirements!:       [...{id!: string, subject!: string, schema!: string, type!: string, minimum!: int}]
	failure_queries!:    [...{id!: string, subject!: string, schema!: string, mechanism!: string, override!: bool, override_roles!: [...string]}]
	observations!:       [...{subject!: string, role!: string, status!: string}]
	dependencies!:       [...{from!: string, to!: string, kind!: string}]
	dependency_queries!: [...{id!: string, left!: string, right!: string}]
	candidates!:         [...{id!: string, actual!: string, required!: string}]
	traces!: [...{
		id!:            string
		kind!:          string
		tolerance_w!:   number & >=0
		output_bounds?: {min!: number, max!: number & >=min}
		samples!: [...{
			time!: number, input_w!: number, output_w!: number, loss_w!: number, stored_delta_w!: number
		}]
	}]
}

// The host computes generic transitive closure of these CUE-selected edges.
edges: {
	anatomy: [for s in input.schemas for r in s.roles for t in input.types
	if r.type == t.id && t.schema != "" {{from: s.id, to: t.schema}}]
	dependency: [for d in input.dependencies
	if list.Contains(["power", "drive", "fluid"], d.kind) {{from: d.from, to: d.to}}]
}
preparation: {snapshot: input, graph: edges}
closure: {
	anatomy:    [...{from: string, to: string}]
	dependency: [...{from: string, to: string}]
}
partials: [...{id: string, compatible: bool, established: bool, residual: string}]

_effective: [for q in input.failure_queries {
	query: q
	roles: list.Concat([
		if q.override {q.override_roles},
		if !q.override {[for s in input.schemas if s.id == q.schema
		for f in s.failures if f.mechanism == q.mechanism for r in f.roles {r}]},
	])
}]

report: {
	case_id: input.id
	system:  "cue"
	evaluation: status: "complete"
	checks: list.Concat([
		[for s in input.schemas {
			subject: s.id
			rule:    "role_ids_unique"
			verdict: #Verdict(list.UniqueItems([for r in s.roles {r.id}]), true)
			detail:  "schema \(s.id) role IDs: \(json.Marshal([for r in s.roles {r.id}]))"
		}],
		[for s in input.schemas for r in s.roles {
			subject: "\(s.id)/\(r.id)"
			rule:    "quantity_positive"
			verdict: #Verdict(r.quantity > 0, true)
			detail:  "effective quantity \(r.quantity) for \(s.id)/\(r.id)"
		}],
		[for s in input.schemas for f in s.failures for r in f.roles {
			subject: "\(s.id)/\(f.mechanism)/\(r)"
			rule:    "candidate_role_exists"
			verdict: #Verdict(list.Contains([for role in s.roles {role.id}], r), input.complete.roles)
			detail:  "failure \(f.mechanism) references role \(r) in \(s.id); roles complete=\(input.complete.roles)"
		}],
		[for req in input.requirements {
			let counts = [for s in input.schemas if s.id == req.schema for r in s.roles if r.type == req.type {r.quantity}]
			let count = list.Sum(list.Concat([[0], counts]))
			subject: req.subject
			rule:    "required:\(req.id)"
			verdict: #Verdict(count >= req.minimum, input.complete.roles)
			detail:  "\(req.schema) has \(count) \(req.type); minimum \(req.minimum); roles complete=\(input.complete.roles)"
		}],
		[for a in input.assemblies for edge in closure.anatomy if a.schema == edge.from {
			subject: a.id
			rule:    "runtime_nested:\(edge.to)"
			verdict: #Verdict(a.runtime_nested, true)
			detail:  "\(a.schema) reaches \(edge.to); runtime_nested=\(a.runtime_nested)"
		}],
		[for s in input.schemas {
			let cycles = [for e in closure.anatomy if e.from == s.id && e.to == s.id {e}]
			subject: s.id
			rule:    "anatomy_acyclic"
			verdict: #Verdict(len(cycles) == 0, true)
			detail:  "\(s.id) self-reachability count \(len(cycles))"
		}],
		[for e in _effective {
			subject: e.query.id
			rule:    "failure_mapping"
			verdict: #Verdict(len(e.roles) > 0, true)
			detail:  "\(e.query.mechanism) effective roles \(json.Marshal(e.roles)); override=\(e.query.override)"
		}],
		[for e in _effective if e.query.override for r in e.roles {
			let found = [for s in input.schemas if s.id == e.query.schema for role in s.roles if role.id == r {role}]
			subject: e.query.id
			rule:    "effective_role:\(r)"
			verdict: #Verdict(len(found) > 0, input.complete.roles)
			detail:  "override role \(r) in \(e.query.schema); matches \(len(found))"
		}],
		[for t in input.traces {
			let bad = [for s in t.samples if math.Abs(#Residual(s)) > t.tolerance_w {s.time}]
			subject: t.id
			rule:    "power_balance"
			verdict: [if len(t.samples) == 0 {"unknown"}, if len(t.samples) > 0 {#Verdict(len(bad) == 0, true)}][0]
			detail:  "\(t.id): \(len(t.samples)) samples, tolerance \(t.tolerance_w) W, violating times \(json.Marshal(bad))"
		}],
		[for t in input.traces if t.output_bounds != _|_ {
			let b = t.output_bounds
			let bad = [for s in t.samples if s.output_w < b.min || s.output_w > b.max {s.time}]
			subject: t.id
			rule:    "output_bounds"
			verdict: [if len(t.samples) == 0 {"unknown"}, if len(t.samples) > 0 {#Verdict(len(bad) == 0, true)}][0]
			detail:  "\(t.id): \(len(t.samples)) samples, output range [\(b.min), \(b.max)] W, violating times \(json.Marshal(bad))"
		}],
	])
	answers: {
		descendants: list.Concat([
			[for s in input.schemas for r in s.roles {schema: s.id, type: r.type}],
			[for edge in closure.anatomy for s in input.schemas if s.id == edge.to
			for r in s.roles {schema: edge.from, type: r.type}],
		])
		shared_dependencies: [for q in input.dependency_queries
		for l in closure.dependency if l.from == q.left
		for r in closure.dependency if r.from == q.right && l.to == r.to {
			query: q.id, dependency: l.to
		}]
		failure_candidates: [for e in _effective for r in e.roles {query: e.query.id, role: r}]
		confirmed:          [for o in input.observations if o.status == "failed" {subject: o.subject, role: o.role}]
		partial_candidates: partials
	}
}
