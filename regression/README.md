# skill-QA regression suite

The skills are the product's program text, and *a prompt has no type checker* —
so their quality is guarded by an executable suite of golden builds that must
keep passing and negative fixtures the gates must keep rejecting. This is the
standing answer to skill quality assurance.

Run it:

```bash
regression/run.sh          # exits non-zero on any failure; tees to last-run.log
./intentpkg verify      # wraps the suite + the oracle manifest + the bundle guard
```

Run trials from within a git checkout — the frozen `TestMain` builds the binary
with `go build`, which stamps VCS metadata; a trial copied standalone outside any
repo needs `GOFLAGS=-buildvcs=false` to build (inside this repo it just works).

The suite is **manifest-driven**: the case list lives in the arrays and blocks of
`run.sh` (`GOLDENS`, `XMODEL`, `XPROV`, `POLYGLOT`, the polyglot-xprov cells, and
the per-fixture negative blocks). A listed trial directory that is missing
**fails** the suite — there are no silent skips (a missing *language toolchain*,
by contrast, is a visible `SKIP`, never a silent pass). All diagnostics tee to
`regression/last-run.log` (gitignored); the tail prints on any failure. **The
suite's `N passed, M failed` line is the source of truth for counts** — no prose
here hand-maintains a number.

## what it guards

- **goldens** — each green trial still builds and tests green: the legacy-format
  set (`kv`, `kv-evolution`, `kv-xmodel`, `multi`, `noteapi`, `counter-ab`) and
  the new single-ledger set (`tdo`, `httpd`, `mcpcalc`, `kv-extracted`,
  `tdo-evolve`); concurrent trials (`multi`, `noteapi`, `httpd`) run under the Go
  race detector. The at-scale `sgx` trial runs its own harness. If a skill or
  corpus edit breaks a happy path, a golden catches it.
- **xmodel cells** — a different model *family*'s clean-room implementation still
  passes the frozen oracle (the portability guard): `kv-haiku`, `multi-sonnet`,
  `multi-haiku`, `noteapi-sonnet`, `tdo-haiku`, and `httpd-haiku` (run under
  `-race`, since it is httpd's concurrent twin). `noteapi-haiku` is deliberately
  excluded: a documented startup TOCTOU flakes under contention, and a flaky
  golden poisons the guard.
- **cross-provider cells** — a different *provider* (OpenAI gpt-5.5 / gpt-5.4 via
  codex-cli) clean-room-implements from the build bundle and must pass the
  byte-identical frozen Opus oracle: the Go `XPROV` cells (`kv`/`tdo`) and the
  polyglot-xprov cells (Rust/Python/Ruby). The clean-room audit lives in
  `trials/XPROV-AUDIT.md`.
- **polyglot goldens** — the non-Go trials (`rustcli`, `rustsvc`, `pycli`,
  `rubycli`) each run through the *same* language-agnostic driver gate the product
  uses: `intentpkg check` (stack-aware completeness + freeze pins) then
  `intentpkg build` (the ledger's own compile + behavioral [+ race] gates).
  Toolchain-guarded: a missing `cargo`/`python3`/`ruby` is a visible `SKIP`.
- **driver-gate cases** — the mechanical gates exercised end-to-end on real
  ledgers, each paired with a tamper that must trip a *specific* fail line
  (asserted by grep, not just a non-zero exit): `tdo-driver-gates` (check + the
  re-executing build gate; an oracle tamper trips a `pin mismatch`),
  `kv-extracted-fidelity` (the extraction round-trip; emptying the evidence fails
  check), `newformat-ledger` / `evolved-ledger` (the spec-hash ratchet and its
  authorized-drift branch), `httpd-racegate-evidence` (a triggered race gate must
  carry executed evidence), and `mutation-drill` (the `tdo` reference suite kills
  every sampled mutant — run on a temp copy).
- **oracle manifest** (`oracles.sha1`) — every frozen test file (all goldens,
  both `sgx` copies, and the fixtures) matches its recorded sha256; a quiet oracle
  edit fails here and in `intentpkg check`. The file name says `sha1` for
  historical reasons; the digests are sha256 (see its header).
- **bundle guard** — `intentpkg bundle` is deterministic (byte-identical across
  two runs) and faithful (bundled files equal their sources); the review-role
  bundle leaks no author-context guidance and no domain file (redaction holds).
- **negative fixtures** — every gate must demonstrably reject its known escape:
  - `test-review-rejects-broken` — a non-compiling frozen suite (the sgx escape
    class); the compile gate (`go vet`) must reject it.
  - `racy-harness` — a data race that passes plain `go test` but must fail
    `go test -race` (proves `-race` itself catches what plain test misses).
  - `race-narrated` — a full, check-passing ledger whose `review.race_gate`
    *narrates* a passing `-race` while the implementation has a real data race;
    `build` must **re-execute** `-race` and refuse it. This is the fixture that
    proves the race gate is executed, not trusted (the 0.5.0 hardening).
  - `defect-valve` / `repair-swap` — `intentpkg repair` admits a scaffolding-only
    fix to a frozen test but refuses one that touches an assertion line, including
    a multiset-balanced assertion *swap* (guards the positional diff).
  - `vacuous-test` — a test that passes against a deliberately empty stub (the
    stub-baseline escape). Under `-tags stub` the vacuous test still passes while a
    strengthened test fails; both pass against the real impl. Mechanizes the
    stub-baseline signal (`skills/test.md`) the way `racy-harness` mechanizes `-race`.

## adding a case

- **golden** — a trial directory that builds + tests green: add a line to the
  `GOLDENS` array (with its race mode), or to `XMODEL` / `XPROV` for a
  cross-model / cross-provider cell, or to `POLYGLOT` for a non-Go trial gated
  through `intentpkg check`/`build`. Add its frozen test files to
  `regression/oracles.sha1`.
- **negative** — an input a gate must reject: add the self-contained fixture
  under `regression/cases/<name>/` and a block in `run.sh` that asserts the
  rejection — and, when the rejection has a specific reason, **grep the driver's
  actual fail line** (not just a non-zero exit) so the case cannot pass for the
  wrong reason. The principle: **every gate must demonstrably reject its known
  escape, and every new real-world escape becomes a fixture here.**

## what this is and isn't

It **is** the executable backstop the agent-as-runtime model otherwise lacks: a
way to notice when a skill or corpus edit silently changes observable behavior.
It **is not** a unit test of prompt wording — it tests observable output on real
bundles, the only thing that bears on "is this still a good skill?". Skill
version stamps (frontmatter `version:`) + this suite + `skills/skill-review.md`
(the meta-gate — CI/regression-enforced, with an automatic git hook on the
roadmap — that reviews any `skills/` or `domains/` diff against these cases and
refuses to pass without a clean run) together are the skills' quality regime.
