# Changelog

All notable changes to intentpkg are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project aims to
follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.5.0] — 2026-07-03

A hardening release: the gates that are the point of the tool are tightened so a
narrated-but-false ledger can no longer slip past `build`, and the driver's own
docs are corrected to match the binary. The pipeline's shape is unchanged; the
change is that several gates now *bite* where they previously trusted a value the
ledger recorded.

### Changed
- **The race gate is re-executed live whenever it is triggered.** *(Behavior
  change.)* When any intent carries a concurrency operator (`merges_responses` /
  `tolerates_partial_failure` / `times_out_in`), `build` now runs `gates.race`
  (e.g. `go test -race`) itself and grades the live exit status — it no longer
  trusts the `review.race_gate.exit_status` the ledger recorded. **A ledger that
  narrated a passing `-race` run but whose implementation has a real data race is
  now refused by `build`** where it previously passed. The one skip (no redundant
  second run when `gates.race` is byte-identical to `gates.test` and the
  behavioral gate already ran green this build) applies **only** to a stack with
  no separate detector invocation (Rust/Python/Ruby — verified against every
  trial of each). On a stack with a real detector (Go, or an
  empty/unrecognized stack — the same default every other stack-aware check in
  this driver falls back to), an identical `gates.race`/`gates.test` pair is
  itself refused: **`build` now fails a Go ledger whose race gate does not
  actually invoke the race detector**, closing a review-caught bypass where the
  skip's command-equality check, without the stack condition, let a Go ledger
  disable the live race re-verification entirely by pointing `gates.race` at
  the plain test command.
- **Format detection no longer sniffs appended keys.** `isNewFormat` now keys
  only on structural, authored-at-creation top-level keys (`ledger_format`,
  `spec_sha256`, `derivation_notice`, `suite`). `history`, `change_events`, and
  `derivation` are appended to *any* ledger by `repair`/`evolve`, so sniffing
  them silently flipped a repaired legacy ledger to new-format and then
  mis-linted it. A post-repair legacy ledger now stays legacy, and `trials/sgx`
  again validates as the legacy at-scale trial it is.
- **The extraction-fidelity gate arms on a `candidate_total` partition, not only
  on `provenance: extracted`.** Any ledger that records a `fidelity:` block with
  a `candidate_total` now has its round-trip arithmetic checked
  (`passed + confirmed_gaps == candidate_total`, non-empty evidence), so a
  fidelity partition can no longer be recorded without being validated.
- **`repair` re-pins the frozen oracle.** After a scaffolding-only defect-fix
  swap, `repair` now updates the ledger's `suite.oracles` pin to the new file
  hash, so `check` passes on the repaired tree without a manual re-pin.

### Added
- **`build --gate-timeout N`** — overrides the per-gate execution timeouts
  (defaults: 300 s for the compile gate, 600 s for the behavioral/race gates)
  with a single N-second value, for slow toolchains or tight CI budgets.
- **`build-lock.yaml` records `driver_version`** — the provenance stamp now
  carries the driver version that produced the bundle.

### Fixed
- **Freeze completeness — `check` fails on an unpinned frozen test.** A test file
  living under the suite tree that is *not* listed in `suite.oracles` now fails
  `check`, closing the gap where an unpinned (thus unfrozen, mutable) test file
  could sit beside the frozen ones and escape the freeze.
- **Timed-out gate subprocesses are killed as a group.** `runShell` now signals
  the gate command's process *group* on timeout, so a gate that spawns children
  and then hangs no longer leaves orphaned processes running after the driver
  moves on.
- **The Ruby defect-valve assertion pattern.** The assertion-preservation matcher
  in `repair` could never match Minitest::Spec `must_*` / `wont_*` expectations,
  so a Ruby scaffolding diff that actually touched an assertion could have slipped
  the control. The pattern now matches that family.
- **Documentation and skill corrections.** Removed the non-existent `--strict`
  flag and the `STATUS.md`-rendering claims from the docs and skills, corrected
  the README build transcript to the driver's real output strings, and brought
  the HTML reference / ledger-format / security pages in line with the binary.

### Migration
- **No ledger-schema change; some gates now bite where they trusted a recorded
  value.** No field was added, removed, or renamed in `tests/intent-map.yaml`, so
  no edit is required to parse an existing ledger. But a ledger that *narrated* a
  green gate it cannot actually reproduce will now be refused:
  - **Concurrent specs:** ensure the implementation genuinely passes `gates.race`
    live — the recorded `review.race_gate.exit_status` is no longer trusted. On
    a Go (or unrecognized-stack) ledger, `gates.race` must also differ from
    `gates.test` (point it at a real `-race` invocation) — an identical pair
    now fails outright rather than being treated as already covered.
  - **Frozen suites:** list **every** test file under the suite tree in
    `suite.oracles` (pin it), or `check` now reports it as unpinned.
  - **Fidelity blocks:** any `fidelity:` block carrying a `candidate_total` now
    has its arithmetic validated even without `provenance: extracted`.
  - **Repaired legacy ledgers** stay legacy after this release (they no longer
    flip to new-format on an appended `history`) — no action required.

## [0.4.0] — 2026-07-03

First public release. intentpkg moves from a private development repository to a
public one under its own GitHub org, with fresh history. This pass is release
engineering, decoupling from private infrastructure, and honesty — the pipeline's
shape is unchanged.

### Added
- **GitHub Pages documentation** — the guides and analyses render at
  <https://intentpkg.github.io/intentpkg/> (source under `docs/`), including a CLI
  reference (`docs/reference.html`) and a field-by-field ledger-format guide
  (`docs/ledger-format.html`). Relative links within `docs/` keep working under
  the Pages base path.
- **`ledger_format` field** — a forward-compatible, top-level version marker on
  the ledger, so a future schema change can be detected instead of silently
  mis-parsed. *Ledger-schema note:* existing ledgers omit the field and are read
  as the current format; no migration is required for this release.
- **Governance and CI** — project governance docs and a continuous-integration
  workflow that runs the regression suite and asserts the embedded corpus matches
  the on-disk one.

### Changed
- **Renamed to `intentpkg` under the new org.** The Go module path is now
  `github.com/intentpkg/intentpkg` (was the bare `intentpkg` module). Install with
  `go install github.com/intentpkg/intentpkg@latest`, or clone from
  <https://github.com/intentpkg/intentpkg>.
- **Self-maintaining version.** The version the driver reports is now derived
  automatically rather than a hand-maintained constant that could drift from the
  release tag.
- **Stack-aware defect valve.** `repair`'s assertion-preservation logic is now
  language-aware across all four verified stacks (it was Go-only), so the frozen
  defect valve behaves consistently on Rust, Python, and Ruby ledgers.

### Fixed
- **`bundle --out` data-loss guard.** Bundling into an existing, non-empty output
  directory no longer silently overwrites its contents; the driver refuses rather
  than clobber.
- **YAML block-scalar evidence preservation.** Multi-line block-scalar values in a
  ledger (e.g. pasted compile/race gate output recorded as review evidence) are
  now round-tripped intact instead of being truncated or reflowed.

### Removed
- **kb-instance coupling and personal fixtures.** The private kb-corpus references
  and personal test fixtures are gone; the repository no longer depends on any
  private infrastructure and reads cleanly to a stranger.

## [0.3.0] — 2026-06-21

Cross-provider evidence extended to the non-Go stacks, plus an Opus-vs-Codex
implementation comparison.

### Added
- **Four cross-provider cells** — OpenAI `gpt-5.5` (codex-cli) clean-room-implements
  the Rust cli (`rkv`), the Rust service (`rkvd`, concurrent `/batch` race gate),
  Python (`pykv`), and Ruby (`rbkv`) contracts from the `--role build` bundle (no
  tests) and passes the **byte-identical frozen Opus oracle**:
  `trials/{rustcli,rustsvc,pycli,rubycli}-gpt-5.5`. Run as `pxprov:*` cells in the
  suite; oracles pinned; clean-room audited (oracle-canary 0) in
  `trials/XPROV-AUDIT.md`. Suite is 46/46.
- **`trials/OPUS-VS-CODEX.md`** — a controlled clean-room comparison: both providers
  implement all four contracts and pass the frozen oracles (8/8). Documents the
  character difference (Opus defensive about the environment, ~20–40% larger;
  Codex defensive about the caller, leaner), the recurring decision patterns, and
  **a latent bug found on each side** in the space the tests leave open — confirming
  the cross-model-as-ambiguity-detector thesis, now cross-provider.

### Changed
- Honest limits + evidence register (README / `intentpkg.html`): cross-provider
  evidence is no longer "thin / Go cli-tool only" — it spans three non-Go languages
  and the service domain.

## [0.2.0] — 2026-06-21

Multi-language support: the pipeline and driver are no longer Go-only.

### Added
- **Stack-aware driver.** `check`'s bidirectional completeness is now
  language-aware (`langConv`/`discoverTests` in `check.go`), selected by the
  ledger's top-level `stack:` field; an unknown/empty stack defaults to Go, so
  every existing ledger is unchanged. `build` was already language-agnostic (it
  runs the ledger's own `gates.*` commands).
- **Stack adapters** `domains/_stacks/rust.md`, `python.md`, `ruby.md` (gate
  commands, test tree, framework idiom, `test_<id>_<slug>` naming). The bundler
  now ships **all** stack adapters, not just Go.
- **Four new green goldens**, each built end-to-end through describe → test →
  fresh-context review → build, gates biting, and pinned in the regression suite:
  - `trials/rustcli` (rkv — a kv CLI) and `trials/rustsvc` (rkvd — a hand-rolled
    concurrent HTTP kv service with a multi-threaded `/batch` stress test, the
    concurrency/race-gate path);
  - `trials/pycli` (pykv — Python, stdlib `unittest`);
  - `trials/rubycli` (rbkv — Ruby, stdlib `minitest`).
  All zero-third-party. Run as `polyglot:*` cells; oracles pinned in
  `regression/oracles.sha1`. Suite is 42/42.
- `regression/run.sh` gained a toolchain-guarded polyglot section and a **visible
  SKIP** state (never a silent pass) for an absent toolchain.

### Changed
- Honesty: README / `intentpkg.html` / `GETTING_STARTED.md` no longer say "only
  Go is exercised" — they state the four verified stacks and how to add one.

## [0.1.0] — 2026-06-20

First tagged release: the describe → test → build pipeline, the single-ledger
format, and the stdlib-only Go driver, packaged for external use. This release is
the "go-live" pass over an already-working internal system — legal, onboarding,
honesty, and robustness rather than new pipeline capability.

### Added
- `LICENSE` (Apache-2.0) for the driver code, `NOTICE`, and `LICENSE-DOCS`
  (CC-BY-4.0) for the documentation, corpus, specs, intents, and tests. The
  repository's spec/intents/tests license is now the standard CC-BY-4.0 and the
  previously-undefined "ISL" reference in the prose is gone. Frozen trial fixtures
  under `trials/` retain a historical `license: ISL` frontmatter field — they are
  immutable freeze artifacts, superseded by `LICENSE-DOCS`.
- `GETTING_STARTED.md` — the end-to-end runbook for onboarding your own repo: the
  per-stage model contract, the bring-your-own-API-key requirement, an
  order-of-magnitude cost/time estimate, and the data-egress note.
- `SECURITY.md` — the trust boundary (executing verbs run ledger gate commands;
  source is sent to your model provider; redaction is not a sandbox), hardening
  recommendations, and how to report a vulnerability.
- `intentpkg help` / `--help` / `-h` and `intentpkg version` / `--version` / `-v`.
  Previously both errored as an unknown verb.
- YAML parser: inline `#` comments on block scalar values are stripped (quote- and
  flow-aware), so a hand-edited ledger value like `verdict: ready  # note` no
  longer silently breaks a gate or the ratchet. New conformance tests cover it.
- `build-lock.yaml` now stamps the `bundled:` date the driver actually knows.

### Changed
- Documentation honesty: `intentpkg.html`, `README.md`, and `skills/test.md` no
  longer claim the driver spawns the reviewer or canary contexts — the driver
  makes no model calls; the agent runtime runs the contexts. The developer-
  experience surface now carries a status callout. The `intentpkg describe`/`test`
  stub output states plainly that it prints the next step and writes nothing.
- The fidelity claim is corrected: `check` validates an extracted spec's fidelity
  block; gating publication on the fidelity *score* is roadmap (uncalibrated).
- `sgx` is described accurately: green as an at-scale build proof under its own
  `go test` harness (`sgx-atscale`), but its ledger predates the single-ledger
  format, so `intentpkg check`/`build trials/sgx` do not pass on it (re-port is
  roadmap).
- Scope is stated: v1 is exercised for Go projects only.
- `build-lock.yaml`'s header comment now accurately describes which fields the
  driver fills vs. which the agent harness records.

### Fixed
- `evolve` no longer reports false success: on a repo with no committed git
  baseline it writes an honest note instead of pasting a `git diff` usage error
  into the change set, and its final message no longer claims the LLM-handoff
  steps "ran end-to-end" when the driver only ran the mechanical gates.
- `drill` and `repair` are interrupt-safe: a SIGINT/SIGTERM (or panic) during the
  in-place mutation restores the source / frozen oracle to its pre-run bytes
  instead of leaving a mutant on disk.
- `describe`/`test`/`evolve` printed the target directory's basename in their
  next-step commands, which were unrunnable from the user's working directory;
  they now print the actual path.

[0.5.0]: https://github.com/intentpkg/intentpkg/releases/tag/v0.5.0
[0.4.0]: https://github.com/intentpkg/intentpkg/releases/tag/v0.4.0
