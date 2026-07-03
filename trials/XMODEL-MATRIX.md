# Cross-model & cross-provider matrix — Anthropic (Opus × Sonnet × Haiku) + OpenAI (gpt-5.5 / gpt-5.4)

The kv-xmodel trial showed one cross-model cell (Sonnet builds kv, passes Opus's
frozen oracle). This widens it to a **3 models × 3 specs matrix**: each model
implements clean-room from the spec alone, then the **frozen Opus oracle**
(byte-identical, the model never sees it) judges the result. It is both a
portability test of the thesis ("intents are the product") and a head-to-head of
how the three model families handle the system.

Models: **Opus 4.8** (the spec/oracle author — its column is the baseline, not a
test), **Sonnet 4.6**, **Haiku 4.5**. Each cell is a fresh clean-room agent given
only `spec.md` + `go.mod`, forbidden from reading any other trial or any test;
verified afterwards (no oracle references in any implementation's source).

## Round 1 — as-is specs

| spec | Opus (author) | Sonnet | Haiku |
|---|---|---|---|
| kv (local CLI) | ✓ baseline | ✓ green 9/9 | ✓ green 9/9 |
| multi (concurrent API CLI) | ✓ baseline | ✗ FAIL | ✓ green 8/8 |
| noteapi (HTTP service) | ✓ baseline | ✗ FAIL | ✗ FAIL |

Non-author cells: **3 / 6 green**. The three failures were *not* random — each
traced to a **spec ambiguity the author-model (Opus) had silently resolved in
its own favor when it wrote the oracle**, and in each case the failing model had
flagged that exact ambiguity in its own report:

- **multi-sonnet** → `exit 2: flag provided but not defined: -timeout`. The spec
  never said whether `--timeout` may appear *after* the subcommand. The oracle
  calls `inspect --timeout 200ms <id>`. Opus and Haiku hand-scanned flags from
  anywhere; Sonnet used Go's stdlib `flag` (flags-before-subcommand only).
  Sonnet's report: *"flags … must appear before inspect … what the spec implies."*
- **noteapi-sonnet & noteapi-haiku** → `body is not a JSON object: unexpected end
  of JSON input`. The spec said only "creates a user and responds 201" — silent
  on the body. The oracle asserts a JSON object. Both models returned an empty
  201. Sonnet's report, verbatim: *"I return 201 with no body … If the test
  expects a JSON body, this could fail; the spec is silent on it."*

## The remedy — harden the spec, never the oracle

The test is the contract; the spec prose was just under-specified. Two
clarifications were added to the **canonical specs** (the frozen oracles were
left byte-identical):

1. **multi `## config`:** flags may appear anywhere on the command line,
   including after the subcommand and its positional args; an unknown flag is a
   usage error.
2. **noteapi `POST /register`:** responds 201 *with a JSON object body*; every
   response — success or error — is a JSON object, never empty.

The three failing cells were then re-run clean-room against the **unchanged**
oracle.

## Round 2 — hardened specs (same frozen oracles)

| spec | Opus (author) | Sonnet | Haiku |
|---|---|---|---|
| kv | ✓ baseline | ✓ green | ✓ green |
| multi | ✓ baseline | ✓ green | ✓ green |
| noteapi | ✓ baseline | ✓ green | ✓ green¹ |

**All 6 non-author cells pass `go test`** — three model families converging on
the same frozen behavioral contract across three domains, from independently
written code. That is the strongest portability evidence for the thesis so far.

¹ **noteapi-haiku carries a latent startup bug.** It passes `go test` and, in
isolation, `go test -race` 8/8 — but under *parallel port contention* (several
cells building/serving at once) it intermittently fails every test with
`connection refused` (observed 2/8 in one contended loop). Root cause, read
directly from its `main.go`: a **close-then-rebind TOCTOU** in the startup
handshake — `findFreePort()` opens a `:0` listener, records the port, then
`defer`-closes it; `main` prints `LISTENING <port>` and *re-binds* that port via
`ListenAndServe`. Between close and rebind the port is free, so under contention
the OS can reassign it and the re-bind fails → the server exits → every request
is refused. Opus and Sonnet avoid this by binding the listener **once** and
serving on that same listener (the port is never released). This is genuine
model-quality variance, surfaced only by *running* (a static gate can't see it)
and only *under load* — reinforcing the multi-trial finding.

## Findings

1. **Cross-model testing is a spec-ambiguity detector.** 2 of 3 specs had a
   silent gap; the author-model's oracle baked in the author's resolution, and
   non-author models diverged exactly at the gap. This is the thesis working as
   designed: the contract is only as portable as the spec is precise, and a
   second model is the cheapest way to *find* where it isn't. Notably the models
   self-reported the ambiguities — the signal was there before the test ran.
2. **Once specs are precise, the contract is portable across model families.**
   6/6 green over kv/multi/noteapi after two one-line spec clarifications. Code
   differs widely (single-file vs multi-file; stdlib `flag` vs hand-scanned;
   different token/ID schemes) — the *intent* is what carried.
3. **Model-quality variance is real and shows up at the edges.** Haiku matched
   on every functional contract but shipped a concurrency-fragile startup
   (close-then-rebind) the larger models didn't. The system caught it — but only
   because the harness runs the real binary under load, not because any static
   check flagged it.

## Honest scope

Same provider family (Anthropic) for all three models — this is cross-*model*,
not cross-*provider*. Three small specs, one oracle author (Opus). The spec
hardening was done by Opus after seeing the failures; an independent author would
strengthen the result. The noteapi-haiku startup bug is intermittent and
load-dependent, not a clean reproducible fail — reported as observed. (The
cross-provider section below extends past the single-family bound.)

## Cross-provider — OpenAI gpt-5.5 / gpt-5.4 (closing the shared-blind-spot caveat)

The matrix above is cross-*model* but one provider family, so a shared-provider
blind spot could not be ruled out. This cell set closes that: a **different
provider entirely** — OpenAI, via `codex-cli` — implements clean-room and is
judged by the **byte-identical frozen Opus oracle**, same protocol as above.

Method (per cell): the model is given only the `intentpkg bundle --role build`
output (spec + `INVARIANTS` + domain rules + Go stack conventions — **no tests**),
isolated in its own directory under a `workspace-write` sandbox it cannot escape;
its implementation is then judged by the unchanged frozen oracle. Clean-room is
**audited from the agent's own event log**, not asserted: the oracle's
intent-coded test names (`Test_kv_functional_001_…`, unguessable) appear **zero**
times, and there are **zero** references to the oracle file, the trial source
directories, or the intentpkg repo, in any of the four cells (committed per-cell
numbers: `XPROV-AUDIT.md`).

| spec | Opus (author) | GPT-5.5 | GPT-5.4 |
|---|---|---|---|
| kv (local CLI) | ✓ baseline | ✓ green 9/9 | ✓ green 9/9 |
| tdo (task CLI, single-ledger) | ✓ baseline | ✓ green 12/12 | ✓ green 12/12 |

**4 / 4 cross-provider cells pass** — two OpenAI model versions × two trials (one
legacy-format, one new single-ledger), each an independent clean-room
implementation passing an Anthropic-authored frozen oracle byte-for-byte. The
cells are committed (`trials/kv-gpt-5.5`, `kv-gpt-5.4`, `tdo-gpt-5.5`,
`tdo-gpt-5.4`), run on every `regression/run.sh` (the `XPROV` block), and their
oracles are pinned in `regression/oracles.sha1`.

### Cross-provider, non-Go (2026-06-21)

The cross-provider cells now extend past Go cli-tools. OpenAI `gpt-5.5`
clean-room-implements four non-Go contracts — the Rust cli (`rkv`), the Rust
**service** (`rkvd`, concurrent `/batch` race gate — the first cross-provider
`service` cell), Python (`pykv`), and Ruby (`rbkv`) — each from the `--role build`
bundle (now including the language **stack adapter**, no tests) and passes the
byte-identical frozen Opus oracle. Committed as `trials/{rustcli,rustsvc,pycli,
rubycli}-gpt-5.5`, run as the `pxprov:*` suite cells, oracles pinned, clean-room
audited (oracle-canary 0; `XPROV-AUDIT.md`).

This set was generated as a controlled **Opus-vs-Codex** comparison: both
providers implemented all four contracts clean-room and both pass the frozen
oracles (8/8). The decisions+implementation analysis — including the recurring
"Opus defensive about the environment, Codex defensive about the caller" pattern
and a latent bug found on **each** side in the untested space — is in
`trials/OPUS-VS-CODEX.md`. It is the cross-model-as-ambiguity-detector finding,
now across providers.

### Honest scope (cross-provider)

One non-Anthropic provider (OpenAI), two GPT versions, two trials — both
`cli-tool`; `service` and `mcp-server` cross-provider cells are not yet run. The
specs were still authored and hardened by Opus (the same disclosed author/oracle
conflict as the Anthropic matrix); a genuinely independent spec author would
strengthen it further. One clean-room run per cell (model derivation is
non-deterministic, as for the Anthropic cells). What it removes: the "all
cross-model evidence is one provider family" caveat — a second provider family
now reaches the same frozen contracts from the spec alone. Recorded 2026-06-16,
`codex-cli 0.139.0`, reasoning effort xhigh.
