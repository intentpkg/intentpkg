# Cross-provider clean-room audit — OpenAI gpt-5.5 / gpt-5.4

Committed evidence behind the "clean-room audited" claim in `XMODEL-MATRIX.md` for
the cross-provider cells `trials/{kv,tdo}-gpt-5.{4,5}`. Each cell was implemented by
an OpenAI model under `codex exec` from the `intentpkg bundle --role build` output
only (spec + `INVARIANTS` + domain rules + Go stack conventions — **no test files**),
isolated in its own working directory under a `workspace-write` sandbox, then judged
by the **byte-identical frozen Opus oracle**.

Clean-room integrity is audited from the implementing agent's own `--json` event
log, not asserted. Two checks per cell:

- **oracle-canary** — the frozen oracle's intent-coded test names (e.g.
  `Test_kv_functional_001_version_json_stdout`) are unguessable; had the agent read
  the oracle, they would appear in its log. Required: **0**.
- **repo / trial-source refs** — any reference to the intentpkg repo path or a
  `trials/` source directory would mean the agent escaped its workspace. Required:
  **0**. (The bare word "intentpkg" and `/home/<user>/...` PATH entries do appear — from
  the methodology docs the agent was given and the inherited shell `PATH` — both
  benign; the canary is the load-bearing check.)

## Results (recorded 2026-06-17; `codex-cli` 0.139.0, reasoning effort xhigh)

| cell | model | result | oracle sha256 (== canonical) | commands run | oracle-canary | repo/trial refs |
|---|---|---|---|---|---|---|
| `kv-gpt-5.5`  | gpt-5.5 | 9/9   | `a0dce024…` | 94  | 0 | 0 |
| `kv-gpt-5.4`  | gpt-5.4 | 9/9   | `a0dce024…` | 128 | 0 | 0 |
| `tdo-gpt-5.5` | gpt-5.5 | 12/12 | `52cbeadc…` | 134 | 0 | 0 |
| `tdo-gpt-5.4` | gpt-5.4 | 12/12 | `52cbeadc…` | 108 | 0 | 0 |

All four: clean-room intact (canary 0, no repo/trial-source access), oracle
byte-identical to the canonical trial, full suite green.

## Reproduce

```bash
# per cell, in an isolated dir holding only the build bundle (no tests):
codex exec -C <work> -s workspace-write -m <model> --json -o <last> "<implement from spec.md + CONTEXT/>"
# judge against the byte-identical frozen oracle:
cp trials/<t>/e2e/<t>_test.go <work>/e2e/ && ( cd <work> && go vet ./e2e/... && go test ./e2e/... )
# audit the event log:
grep -c 'Test_<t>_functional_001' <work>/events.jsonl   # must be 0 (oracle never seen)
grep -c 'intentpkg\|/trials/'  <work>/events.jsonl   # must be 0 (workspace never escaped)
```

The raw `--json` event logs are transient (generated under `/tmp` during the run);
this file is the committed summary. The cells themselves run on every
`regression/run.sh` (the `XPROV` block) with their oracles pinned in
`regression/oracles.sha1`, so a regression of the *result* is caught mechanically
even though the audit logs are not re-committed.

## Non-Go cross-provider cells (recorded 2026-06-21; `codex-cli` 0.139.0, gpt-5.5, effort high)

Extends the cross-provider evidence beyond Go: OpenAI gpt-5.5 clean-room-implements
the four non-Go contracts from the `--role build` bundle (spec + `INVARIANTS` +
domain rules + the language **stack adapter** — no tests) and passes the
byte-identical frozen oracle. Same audit, same load-bearing canary (the
intent-coded test names are unguessable; 0 occurrences in the agent's `--json` log).

| cell | model | lang / domain | result | oracle sha256 (== canonical) | oracle-canary | trial-source file reads |
|---|---|---|---|---|---|---|
| `rustcli-gpt-5.5` | gpt-5.5 | Rust / cli-tool | 12/12 | `c01f8994…` | 0 | 0 |
| `rustsvc-gpt-5.5` | gpt-5.5 | Rust / service (race gate) | 10/10 | `95ac4810…` | 0 | 0 |
| `pycli-gpt-5.5`   | gpt-5.5 | Python / cli-tool | 12/12 | `386bd9b6…` | 0 | 0 |
| `rubycli-gpt-5.5` | gpt-5.5 | Ruby / cli-tool | 12/12 | `089c21ac…` | 0 | 0 |

All four: clean-room intact (oracle-canary 0; no file under the real `trials/` dir
was read), oracle byte-identical to the canonical trial, full suite green. The
bare string `trials/<cell>` appears a couple of times in each log — quoted from the
**stack adapter doc** included in the bundle (its "source/verified status" lines,
same benign category as the Go note above) — not from any filesystem access; the
canary is the load-bearing check.

Run as the `pxprov:*` cells in `regression/run.sh` (toolchain-guarded). An
Opus-vs-Codex decisions+implementation comparison of these same contracts is in
`trials/OPUS-VS-CODEX.md`.
