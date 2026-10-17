# Submission

## Setup and execution

Run `python3 submission/check.py INPUT.json` from the capsule, or invoke the script by absolute path from another working directory. It resolves its CUE source, tools.json, and scratch directory relative to the script. The installed CUE CLI reports v0.18.0-rc.1; the module declares language v0.18.0, and audit.cue enables @experiment(functions). No installation or rebuild is required.

The catalog consists of two simulation_models, one latent_schemas entry, one failure_profiles entry, and instance.yaml. Files use JSON syntax, which is valid YAML. Existing manufacturer and failure mechanism IDs are referenced directly. Every role explicitly declares quantity 1 and required true; every profile cause has weight 1. Schema fallback mappings mirror the profile candidates.

Both model files retain latent_schema_id. The explicit instance latent_anatomy selection implements the documented Model.ApplyTo limitation.

## Native versus host work

All audit semantics execute in audit.cue: input field types and required fields, positive dt/speed constraints, sample ordering, pair membership and nominal-head consistency, numerical physics expressions and tolerances, finite collection matching, duplicate/missing contract detection, unknown precedence, verdict classification, and evidence strings.

Python performs JSON parsing, duplicate-key and nonfinite-number rejection, temporary input serialization, CUE invocation, extraction of the CUE-generated report, and output serialization. It does not calculate domain quantities, group runs, select samples, or decide check verdicts. Source files are unchanged at runtime; the wrapped input is written to a temporary directory under scratch and removed afterward. CUE output includes a concrete input envelope and explicit validation constraints so unused missing measurements cannot escape validation.

CUE collection checks use explicit intermediate evidence records where nested scalar comprehensions with local let bindings did not reliably propagate a false member through Contains in an early implementation. This was caught by a wrong-culprit mutation and corrected; the mutation and subsequent structural mutations now fail their intended checks. No checks are delegated to a host-language oracle.

## Validation performed

- The supplied real-runtime probe loaded the addon catalog, constructed both variants with the requested head and flow, selected the authored schema/profile, and materialized all five mechanisms into eight correct role/type pairs with allowed culprits. Projection: scratch/author.json.
- Both public healthy and worked-violation traces match their expected complete check sets and verdicts.
- All six author checks satisfy the successful runtime projection.
- Local tests cover each runtime rule, empty samples, missing second run, equal dt, missing required phase, established operating violation plus a missing phase, zero active baseline, scaled nominal parameters, the speed cap, and independent final-temperature/flow disagreement.
- Malformed cases reject NaN, infinity, zero dt, negative nominal speed, boolean numeric values, missing sample fields, equal sample times, oversized pair groups, and inconsistent nominal head.
- Author mutations cover model removal and every required model property; schema removal, wrong required flag, wrong quantity, and duplicate roles; missing/duplicate/substituted outcomes, wrong culprit, wrong part type and duplicate parts; duplicate/substituted profile entries, wrong weights/hazard modifiers, wrong/duplicate candidate roles. Permuting all relevant lists remains satisfied.
- Local test scripts and results are in scratch/validate.py, scratch/validation.log, scratch/extended.py, and scratch/extended.log. Individual audit executions in these tests took approximately 0.03–0.12 seconds.

## Limits

The known model-to-instance schema attachment limitation is handled by the required instance selection; production code was not changed. This submission has no evidence from hidden tests or compiled source-fault cases. No required audit check is intentionally omitted or unsupported.
