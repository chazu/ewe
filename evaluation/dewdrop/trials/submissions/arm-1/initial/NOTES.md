# Submission

Assigned native system: SWI-Prolog. No installations or rebuilds were needed.

## Run

From any working directory:

    python3 /absolute/path/to/submission/check.py /absolute/path/to/input.json

The launcher resolves the installed SWI-Prolog path from the capsule's tools.json
and executes submission/main.pl. It writes only the requested JSON report to
stdout, returns nonzero for invalid input, and sends diagnostics to stderr.
No source files are generated or changed during evaluation. No external network
access is used.

## Native and host responsibilities

All semantic audit rules run in Prolog: author contracts, exact finite role and
mechanism collections, uniqueness, numerical tolerances, phase selection,
aggregation, unknown/violation precedence, pair grouping, pair validation, and
report construction. Native Prolog also validates input structure, measurement
types, positive dt and nominal speed, and increasing sample times.

Python only reads/serializes JSON, rejects duplicate JSON keys and nonfinite
numbers (including overflow to infinity), invokes SWI-Prolog, forwards output,
and enforces a 28-second process timeout. Python implements no audit verdicts,
policy arithmetic, finite-set reasoning, or defaults. The separate scratch test
driver mutates public inputs and asserts expected outcomes; it is not part of
runtime auditing.

Catalog files use JSON syntax, which is valid YAML, in the real models,
latent_schemas, and failure_profiles directories. The models retain their
latent_schema_id metadata. instance.yaml explicitly selects the schema as
required by the documented Model.ApplyTo limitation. Existing manufacturer,
component type, and mechanism IDs are reused.

## Validation performed

- Ran the supplied real-runtime probe against submission/catalog and saved the
  projection in scratch/author.json. Both models construct with their requested
  nominal head and flow, schema, profile, manufacturer, quality tier, and type.
  Every one of the ten materializations contains the eight required role/type
  pairs and a culprit belonging to the mechanism's candidate set.
- Ran the Prolog auditor on that projection: exactly six satisfied author checks.
- Compared the complete subject/rule/verdict sets against public/healthy_expected.json
  and public/worked_violation_expected.json. Both match exactly.
- Ran scratch/test.py: 85 public and policy-derived cases passed. Coverage includes
  all runtime violations; empty samples; missing phases; violation precedence;
  missing and equal-dt pair members; inconsistent pair heads; excessive pair
  members; zero baselines; numeric/type/missing-field errors; non-increasing time;
  nonfinite inputs; speed cap; altered model properties; schema role/type/count/
  required changes; missing/duplicate failure bindings; absent weights; and
  invalid materialization parts, culprits, or mechanism collections.
- Additional final checks verify boundary inclusion, raw catalog field sets and
  fallback/cause mappings, and invocation from a different working directory.

## Remaining limits

No hidden tests or compiled fault fixtures were available to this participant;
no claim is made about their results. The production Model.ApplyTo schema
attachment limitation remains unchanged and is handled by the supplied explicit
instance selection. No native-language policy limitation was encountered.
