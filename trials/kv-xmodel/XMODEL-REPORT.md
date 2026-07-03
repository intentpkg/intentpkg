# XMODEL-REPORT — cross-model agreement (kv)

The one gap the deep-review follow-through kept flagging as genuinely unprovable
by a single model: **cross-model agreement** — does a *different model family*,
acting as the agent-runtime, converge on the same behavioral contract? This
trial answers it with evidence rather than self-attestation.

## The experiment

The intentpkg thesis is "intents are the product; code is ephemeral." The
falsifiable form: two different model families, each generating code **from the
same spec**, should both satisfy the **same frozen intent contract** (the test
suite) — even though their code differs.

Clean-room protocol (no peeking, enforced):

1. Seed `trials/kv-xmodel/` with **only** `spec.md` (a byte copy of `trials/kv/spec.md`)
   and `go.mod`. No implementation, no tests.
2. **Sonnet** (claude-sonnet-4-6), as the generate-stage runtime, wrote the
   implementation **from the spec alone**, explicitly forbidden from reading
   `trials/kv/` or any `e2e/` test file. Verified after the fact: Sonnet's
   source contains zero references to the oracle (`grep` for `kv_e2e` /
   `intent-map` / `trials/kv/` → none).
3. **Opus's frozen `kv` test suite** — the independent oracle Sonnet never saw —
   was dropped in verbatim (`sha1 e5eb420…`, byte-identical to
   `trials/kv/e2e/kv_test.go`) and run against Sonnet's code.

## Result — green, 9/9

```
go vet ./e2e/...    # exit 0
go test ./e2e/...   # ok  example.com/kvxmodel/e2e  0.234s
  PASS Test_kv_functional_001_version_json_stdout
  PASS Test_kv_functional_002_set_get_roundtrip
  PASS Test_kv_functional_003_set_idempotent
  PASS Test_kv_functional_004_list_json
  PASS Test_kv_functional_005_get_missing_exit4
  PASS Test_kv_functional_006_delete_consent
  PASS Test_kv_functional_007_missing_args_exit2
  PASS Test_kv_functional_008_unknown_command_exit2
  PASS Test_kv_security_001_overwrite_atomic
```

Two model families, generating independently from one spec, satisfy the same
frozen contract. The implementations genuinely differ — Opus wrote
`main.go` + `store.go` (a separate store type with explicit load/save); Sonnet
wrote a single `main.go` (~230 lines) — yet both pass every intent's test,
including the brittle joints the operators target: exit codes (`exits_with`),
the stdout/stderr split (`writes_to`), the destructive stdin-consent flow
(`blocks_on` + `is_destructive`), and atomic overwrite (`is_idempotent`).

## What it proves (and doesn't)

**Proves:** the central agent-as-runtime bet survives a model swap — the spec +
frozen tests carry the behavioral contract across model families; the code is
genuinely ephemeral/interchangeable. This is the strongest single piece of
evidence for "intents are the product."

**Doesn't:** it is one spec, one swap (Opus↔Sonnet, same provider family). It
does not show cross-*provider* agreement (a non-Anthropic model), nor that a
harder spec (multi/noteapi-class, or sgx-class) converges cross-model. Those are
the honest next rungs. But the operator-coverage gap is closed (all 11 green via
kv+multi+noteapi) and the cross-model gap is now demonstrated, not just asserted.

## Honest note on method

This trial was orchestrated by Opus (the session model) spawning Sonnet as a
subagent for the generate step, then Opus ran the oracle and verified Sonnet's
source never touched it. A fully independent run would have a human (or a
separate harness) drive Sonnet end-to-end; the clean-room grep + byte-identical
oracle are the controls that make this credible short of that.
