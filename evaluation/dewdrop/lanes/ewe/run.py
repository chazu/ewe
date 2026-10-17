#!/usr/bin/env python3
"""Run the current Ewe engine; host owns finite counts/anti-joins/report assembly."""
import collections
import json
import math
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent


def reject_constant(value):
    raise ValueError(f"non-finite JSON constant: {value}")


def finite(value):
    if isinstance(value, float) and not math.isfinite(value):
        raise ValueError("non-finite JSON number")
    if isinstance(value, dict):
        for item in value.values():
            finite(item)
    if isinstance(value, list):
        for item in value:
            finite(item)


def generate(data):
    facts = []

    def fact(name, *values):
        facts.append(f"{name}({', '.join(json.dumps(v) for v in values)})")

    for type_ in data["types"]:
        if type_["schema"]:
            fact("type_schema", type_["id"], type_["schema"])
    for schema in data["schemas"]:
        for role in schema["roles"]:
            fact("role", schema["id"], role["id"], role["type"], role["quantity"])
        for mapping in schema["failures"]:
            for role in mapping["roles"]:
                fact("failure", schema["id"], mapping["mechanism"], role)
    for query in data["failure_queries"]:
        # This preserves the authoritative projection's explicit override bit.
        if query["override"]:
            for role in query["override_roles"]:
                fact("override_candidate", query["id"], role)
        else:
            fact("default_query", query["id"], query["schema"], query["mechanism"])
    for row in data["observations"]:
        fact("observation", row["subject"], row["role"], row["status"])
    for row in data["dependencies"]:
        fact("dependency", row["from"], row["to"], row["kind"])
    for row in data["dependency_queries"]:
        fact("dependency_query", row["id"], row["left"], row["right"])
    for trace in data["traces"]:
        tolerance = trace["tolerance_w"]
        if not isinstance(tolerance, (int, float)) or isinstance(tolerance, bool) or tolerance < 0:
            raise ValueError(f"invalid tolerance for {trace['id']}")
        ident = json.dumps(trace["id"])
        facts.append(f"tolerance({ident}, cue {{residual: >=(-({tolerance})) & <=({tolerance})}})")
        if "output_bounds" in trace:
            bounds = trace["output_bounds"]
            low, high = bounds["min"], bounds["max"]
            if any(not isinstance(v, (int, float)) or isinstance(v, bool) for v in [low, high]) or low > high:
                raise ValueError(f"invalid output bounds for {trace['id']}")
            facts.append(f"output_requirement({ident}, cue {{output_w: >=({low}) & <=({high})}})")
        for index, sample in enumerate(trace["samples"]):
            fields = ", ".join(f"{key}: {json.dumps(sample[key])}" for key in
                               ["input_w", "output_w", "loss_w", "stored_delta_w"])
            # CUE performs arithmetic; the host does not calculate the balance.
            facts.append(f"sample({ident}, {index}, cue {{{fields}, "
                         "residual: input_w - output_w - loss_w - stored_delta_w})")
    for candidate in data["candidates"]:
        facts.append(f"candidate({json.dumps(candidate['id'])}, "
                     f"({candidate['actual']}), ({candidate['required']}))")
    source = (HERE / "rules.ewe").read_text().replace("// SNAPSHOT_FACTS", "\n    ".join(facts))
    # Same hard process budget as every other lane; allow realistic work within it.
    return "\n".join(line + " with {work_limit: 2000000, time_limit_ms: 25000}"
                     if line.startswith("ask ") else line for line in source.splitlines()) + "\n"


def evaluate(data):
    binary = os.environ.get("EWE_BIN", "/tmp/dewdrop-ewe")
    with tempfile.TemporaryDirectory(prefix="dewdrop-ewe-") as directory:
        program = Path(directory) / "snapshot.ewe"
        program.write_text(generate(data))
        save = os.environ.get("EWE_SAVE_PROGRAM")
        if save:
            Path(save).write_text(program.read_text())
        process = subprocess.run([binary, "run", "--json", str(program)],
                                 capture_output=True, text=True, timeout=29)
        if process.returncode:
            raise RuntimeError(f"Ewe exited {process.returncode}: {process.stderr}\n{process.stdout[-3000:]}")
        results = [json.loads(line) for line in process.stdout.splitlines() if line.strip()]
    if len(results) != 11 or {row["query"] for row in results} != set(range(1, 12)):
        raise RuntimeError("Ewe omitted required query results")
    evidence = os.environ.get("EWE_SAVE_EVIDENCE")
    if evidence:
        Path(evidence).write_text(json.dumps(results, indent=2) + "\n")
    output = []
    for item in sorted(results, key=lambda row: row["query"]):
        result = item["result"]
        if result["search"] != "complete":
            raise RuntimeError(f"incomplete query {item['query']}: {result.get('reason')}")
        answers = []
        for answer in result["answers"]:
            answers.append({name: value if name == "residual" else json.loads(value)
                            for name, value in answer["bindings"].items()})
        output.append(answers)
    return output


def report(data, results):
    descendants, nested_rows, shared, candidates, confirmed, positive, roles, balanced, compatible, established, bounded = results
    nested = {(row["schema"], row["target"]) for row in nested_rows}
    existing = {(row["schema"], row["role"]) for row in roles}
    positive = {(row["schema"], row["role"], row["quantity"]) for row in positive}
    balanced = {(row["trace"], row["sample"]) for row in balanced}
    bounded = {(row["trace"], row["sample"]) for row in bounded}
    compatible = {row["id"]: row["residual"] for row in compatible}
    established = {row["id"] for row in established}
    checks = []

    def check(subject, rule, verdict, detail):
        checks.append(dict(subject=subject, rule=rule, verdict=verdict, detail=detail))

    def verdict(ok, complete=True):
        return "satisfied" if ok else "violated" if complete else "unknown"

    def role_verdict(schema, role):
        return verdict((schema, role) in existing, data["complete"]["roles"])

    for schema in data["schemas"]:
        sid = schema["id"]
        counts = collections.Counter(role["id"] for role in schema["roles"])
        duplicates = sorted(role for role, count in counts.items() if count > 1)
        check(sid, "role_ids_unique", verdict(not duplicates),
              f"role IDs {sorted(counts)}; duplicate IDs {duplicates}")
        check(sid, "anatomy_acyclic", verdict((sid, sid) not in nested),
              f"completed Ewe nested relation; self-reachability={((sid, sid) in nested)}")
        for role in schema["roles"]:
            check(f"{sid}/{role['id']}", "quantity_positive",
                  verdict((sid, role["id"], role["quantity"]) in positive),
                  f"effective quantity {role['quantity']}; Ewe entails quantity > 0")
        for mapping in schema["failures"]:
            for role in mapping["roles"]:
                check(f"{sid}/{mapping['mechanism']}/{role}", "candidate_role_exists",
                      role_verdict(sid, role),
                      f"failure {mapping['mechanism']} names {role}; role-list completeness={data['complete']['roles']}")
    for requirement in data["requirements"]:
        count = sum(role["quantity"] for schema in data["schemas"] if schema["id"] == requirement["schema"]
                    for role in schema["roles"] if role["type"] == requirement["type"])
        check(requirement["subject"], "required:" + requirement["id"],
              verdict(count >= requirement["minimum"], data["complete"]["roles"]),
              f"schema {requirement['schema']} type {requirement['type']}: count {count}, minimum {requirement['minimum']}")
    for assembly in data["assemblies"]:
        for root, target in sorted(nested):
            if root == assembly["schema"]:
                check(assembly["id"], "runtime_nested:" + target, verdict(assembly["runtime_nested"]),
                      f"Ewe nested({root}, {target}); runtime_nested={assembly['runtime_nested']}")
    for query in data["failure_queries"]:
        effective = sorted(row["role"] for row in candidates if row["query"] == query["id"])
        check(query["id"], "failure_mapping", verdict(bool(effective)),
              f"effective Ewe candidates {effective}; override={query['override']}")
        if query["override"]:
            for role in query["override_roles"]:
                check(query["id"], "effective_role:" + role, role_verdict(query["schema"], role),
                      f"explicit override {role}; schema {query['schema']}; role-list completeness={data['complete']['roles']}")
    for trace in data["traces"]:
        bad = [index for index in range(len(trace["samples"])) if (trace["id"], index) not in balanced]
        check(trace["id"], "power_balance", "unknown" if not trace["samples"] else verdict(not bad),
              f"{len(trace['samples'])} samples; indices outside +/-{trace['tolerance_w']} W: {bad}; CUE arithmetic and Ewe entails")
        if "output_bounds" in trace:
            bounds = trace["output_bounds"]
            outside = [index for index in range(len(trace["samples"])) if (trace["id"], index) not in bounded]
            check(trace["id"], "output_bounds", "unknown" if not trace["samples"] else verdict(not outside),
                  f"{len(trace['samples'])} samples; indices outside inclusive [{bounds['min']}, {bounds['max']}] W: {outside}; Ewe entails")
    unique = {json.dumps(row, sort_keys=True): row for row in checks}
    return {"case_id": data["id"], "system": "ewe", "evaluation": {"status": "complete"},
            "checks": list(unique.values()),
            "answers": {"descendants": descendants, "shared_dependencies": shared,
                        "failure_candidates": candidates, "confirmed": confirmed,
                        "partial_candidates": [{"id": row["id"], "compatible": row["id"] in compatible,
                                                "established": row["id"] in established,
                                                "residual": compatible.get(row["id"], "")}
                                               for row in data["candidates"]]}}


def main():
    if len(sys.argv) != 2:
        raise ValueError("usage: run.py INPUT.json")
    data = json.loads(Path(sys.argv[1]).read_text(), parse_constant=reject_constant)
    finite(data)
    print(json.dumps(report(data, evaluate(data)), allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, RuntimeError, subprocess.TimeoutExpired) as error:
        print(f"ewe lane failed: {error}", file=sys.stderr)
        sys.exit(1)
