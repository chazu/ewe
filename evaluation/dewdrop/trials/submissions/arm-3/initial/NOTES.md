# Ewe submission

Run `python3 submission/check.py INPUT.json`. The script resolves its native source and capsule tool configuration relative to its own path, so callers may use any working directory. No installation, build, network access, or production edits are needed. The assigned prebuilt Ewe executes every audit invocation. Ewe uses its bundled CUE 0.16.1 evaluator; no experimental functions or separate CUE CLI are used.

## Native and host responsibilities

`auditor.ewe` defines the native observation and classification relations. `rules/*.cue` contains embedded CUE expressions inserted into those Ewe observations. These fragments are compiled and evaluated inside Ewe, with the native `math` and `list` imports. All numerical formulas, tolerance comparisons, phase predicates, verdict precedence, missing-evidence classifications, model properties, exact anatomy/profile membership, duplicate counts, and materialization policies are in these native expressions. Ewe proves each classification through `entails` against its computed verdict. Native errors, incomplete evaluation, missing classification, and ambiguous classification produce nonzero status; failed proof search is never treated as satisfaction.

Python parses and validates the JSON boundary (including finite numeric values, required fields/types, positive dt/speed, increasing times, unique run IDs, and malformed pair groups). Its finite collection bookkeeping groups runs by pair, selects the last sample from the validated increasing sequence, selects the two required model IDs and required schema ID, and projects only the raw columns used by each policy. It serializes those observations to temporary Ewe facts, invokes Ewe, decodes the returned string bindings, checks complete one-to-one coverage, and assembles the requested report. It does not calculate numerical residuals or classify policy verdicts. Report details retain the selected raw observations together with the requirement, including all sample values rather than selecting a host-computed witness.

The Ewe milestone has no general native JSON I/O or convenient report projection API. Consequently JSON transport, validation, finite grouping/projection, and report assembly are explicit host work. Temporary Ewe programs live in capsule `scratch/` and are removed after execution. No runtime writes modify submission source.

## Catalog

The five catalog files contain two models, one latent schema, one profile, and the explicit instance selection. Existing manufacturer, component type, and failure mechanisms are referenced. All eight roles have explicit quantity 1 and required true. All mechanism, hazard, and internal-cause weights are 1. Fallback mappings match the profile candidates.

The model metadata retains `latent_schema_id`. `instance.yaml` explicitly enables and selects the same schema, as required by the documented Model.ApplyTo host limitation. Production Go code was not changed.

## Validation performed

- `python3 probe.py submission/catalog > scratch/author.json`: successful real catalog loading, preparation, binding construction, and anatomy resolution for both models and all five mechanisms.
- `python3 submission/check.py scratch/author.json`: all six author checks satisfied.
- Both supplied `public/healthy.json` and `public/worked_violation.json` exactly match their expected `(subject, rule, verdict)` sets, with no extra or dropped checks.
- `python3 scratch/test.py`: 36 passing cases, including the public cases, empty samples, missing pair member, equal dt, operating violation precedence with missing phases, zero active baseline, each numerical failure family, invalid dt/speed, NaN, missing fields, invalid boolean type, non-increasing time, malformed groups, missing/duplicate models, wrong anatomy, duplicate/wrong profile candidates, and invalid materialization. Calls were made from a different working directory. Maximum measured invocation time was approximately 0.53 seconds.

No hidden tests or compiled source mutation cases were available or inspected. No unresolved failure was observed in the public probe and local tests. Scalability beyond these finite public-sized inputs is unmeasured; native execution has an explicit bounded deadline and does not fabricate a report on timeout.
