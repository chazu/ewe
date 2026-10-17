# Submission notes

Assigned native system: Logtalk on the supplied SWI-Prolog backend.

Run python3 submission/check.py INPUT.json from the capsule; the checker
also works from another working directory. Tool paths come from the capsule
tools.json. Existing capsule-local Logtalk setup is reused. The checker sets
LOGTALKHOME and LOGTALKUSER explicitly, and writes compiled scratch artifacts
under capsule scratch/. No installation, production edit, or network lookup
was performed.

## Native and host responsibilities

All audit policy is implemented in auditor.lgt: arithmetic and tolerances,
phase selection, maximum flow, missing-observation classification, violation
precedence, pair grouping and agreement, positive dt/nominal-speed and
increasing-time validation, exact role/mechanism sets, model properties,
materialization outcomes, and verdicts. Finite collection handling is native
Logtalk, including duplicate-sensitive multiset comparisons.

check.py parses JSON, rejects nonfinite values and invalid/missing input
structure or field types, resolves paths/environment, invokes the native
runtime, and serializes its report. It does not calculate audit verdicts.
main.pl is only the SWI JSON/Logtalk loading bridge. Logtalk invokes SWI
primitives for dictionary access/construction, sorting, formatting and list
append; there is no separately implemented Prolog policy. Author projection
absence and mismatches are handled by native contracts, including missing
models/schemas and missing profile weights. Observed values and requirements
or witnesses are included in each native detail.

## Catalog and production evidence

The five catalog artifacts use the supplied catalog layouts and strict keys.
JSON-formatted YAML avoids an additional YAML dependency. Both models retain
latent_schema_id metadata. instance.yaml supplies the documented explicit
latent_anatomy selection because Model.ApplyTo does not attach that metadata.

The command python3 probe.py submission/catalog successfully built both models
through the actual host preparation/factory path. It reported eco head 30000
Pa and flow 0.0002 m3/s, boost head 60000 Pa and flow 0.0004 m3/s, the requested
manufacturer/tier/schema/profile, and five materializations per model.
Every materialization contained the eight expected roles and an allowed
culprit. The auditor returned satisfied for all six author contracts.

## Checks executed

Both public healthy and worked_violation traces matched their complete
expected subject/rule/verdict sets exactly (15 checks each). The worked case
reports the expected heat_balance and thermal_energy violations.

Additional checks derived solely from TASK.md passed:
- Empty observations: all 15 checks unknown.
- Missing pair member; equal dt; final-temperature disagreement.
- Missing operating phase; established violation despite another missing
  phase; zero active baseline.
- Inclusive failed-flow/head thresholds.
- Nonpositive dt/speed, repeated time, NaN, missing sample field,
  boolean-as-number, three-run pair, inconsistent pair nominal head:
  all rejected with nonzero exit status.
- Altered/missing/duplicated model, wrong role type, quantity and required
  flag, wrong candidate set, missing profile weight, nonunit hazard,
  duplicate outcome, wrong culprit, and wrong materialized part type:
  the corresponding author contract was violated.

Evidence is in scratch/author.json, scratch/author-result.json,
scratch/healthy-result.json, scratch/worked-result.json and
scratch/test-results.txt. Runtime execution has been well below the
30-second limit for these public cases.

## Limits

No hidden inputs or compiled hidden faults were available or inspected.
No claims are made about those results. No native language limitation
required dropping or replacing any requested check. The documented host
latent-schema attachment limitation remains and is handled by instance.yaml.
