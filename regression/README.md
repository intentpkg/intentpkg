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

The suite is **manifest-driven**: the case list lives in the `GOLDENS`,
`XMODEL`, and negative-fixture sections of `run.sh`. A listed trial directory
that is missing **fails** the suite — there are no silent skips. All diagnostics
tee to `regression/last-run.log` (gitignored); the tail prints on any failure.
**The suite's `N passed, M failed` line is the source of truth for counts** —
no prose here hand-maintains a number.

## what it guards

- **goldens** — each green trial (`kv`, `kv-evolution`, `kv-xmodel`, `multi`,
  `noteapi`, `counter-ab`) still builds and tests green; concurrent trials run
  under the Go race detector. If a skill or corpus edit breaks a happy path,
  the golden catches it.
- **counter-ab oracle pin** — the Opus-authored frozen oracle is unchanged (the
  two-LLM-split proof).
- **xmodel cells** — a different model family's clean-room implementation still
  passes the frozen oracle (the portability guard). `noteapi-haiku` is
  deliberately excluded: a documented startup TOCTOU flakes under contention, and
  a flaky golden poisons the guard.
- **oracle manifest** (`oracles.sha1`) — every frozen test file matches its
  recorded sha256; a quiet oracle edit fails here and in `intentpkg check`.
- **bundle guard** — `intentpkg bundle` is deterministic (byte-identical across
  two runs) and faithful (bundled files equal their sources); the review-role
  bundle leaks no author-context guidance and no domain file (redaction holds).
- **negative fixtures** — every gate must demonstrably reject its known escape:
  - `test-review-rejects-broken` — a non-compiling frozen suite (the sgx escape
    class); the compile gate (`go vet`) must reject it.
  - `racy-harness` — a data race that passes plain `go test` but must fail
    `go test -race` (the concurrent-code analogue; proves the race gate is real,
    not narrated).
  - `vacuous-test` — a test that passes against a deliberately empty stub (the
    stub-baseline escape). Under `-tags stub` the vacuous test still passes while a
    strengthened test fails; both pass against the real impl. Mechanizes the
    stub-baseline signal (`skills/test.md`) the way `racy-harness` mechanizes `-race`.

## adding a case

- **golden** — a trial directory that builds + tests green: add a line to the
  `GOLDENS` (or `XMODEL`) array in `run.sh` with its race mode. Add its frozen
  test files to `regression/oracles.sha1`.
- **negative** — an input a gate must reject: add the self-contained fixture
  under `regression/cases/<name>/` and a block in `run.sh` that asserts the
  rejection. The principle: **every gate must demonstrably reject its known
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
