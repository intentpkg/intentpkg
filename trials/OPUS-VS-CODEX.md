# Opus vs Codex — cross-provider clean-room comparison (non-Go)

A controlled comparison of how two model families from **different providers**
implement the *same* frozen intentpkg contract, across three non-Go languages.
Extends the cross-provider evidence beyond the Go `*-gpt-5.*` cells
(`XPROV-AUDIT.md`) and re-confirms the thesis that **cross-model runs are a
spec-ambiguity detector** — now cross-*provider*, and now finding concrete
underconstraints (and latent bugs) in the space the frozen tests leave open.

## Method

For each of the four non-Go contracts, both providers implemented from the
`intentpkg bundle --role build` output only (spec + `INVARIANTS` + domain rules +
the language stack adapter — **no test files**), each in its own isolated
directory, then each implementation was judged against the **byte-identical
frozen oracle** the Anthropic author froze.

- **Opus** (Anthropic, `claude-opus`) — clean-room, via the Agent runtime.
- **Codex** (OpenAI `gpt-5.5`, `codex-cli` 0.139.0, reasoning effort high) —
  clean-room, via `codex exec -s workspace-write`. Committed as the
  `trials/*-gpt-5.5` cross-provider cells; clean-room audited from the agent's
  own `--json` log (oracle-canary 0 — see `XPROV-AUDIT.md`).

Contracts: `rkv` (Rust cli-tool), `rkvd` (Rust service — concurrent `/batch`,
race gate), `pykv` (Python cli-tool), `rbkv` (Ruby cli-tool).

## Result — portability holds across providers

**8/8 green.** Two providers × four contracts (three languages) all pass the
same byte-identical frozen oracles: `rkv` 12/12, `rkvd` 10/10 (incl. the
multi-threaded `/batch` race gate), `pykv` 12/12, `rbkv` 12/12. The contracts are
specified tightly enough that two unrelated model families converge on
byte-equivalent observable behavior across the *entire pinned surface* —
including full Unicode round-trips and atomic-write durability. The oracle, not
the author, is the source of truth, and it holds across the provider boundary.

## Character difference

> **Opus is defensive about the environment; Codex is defensive about the caller.**

Opus writes the *teaching / defensive* implementation: consistently 20–40% larger
(491 vs 395, 826 vs 645, 251 vs 192, 205 vs 129 LOC), heavily doc-commented,
module/typed-exception structured, and defensive on the operational edges a
persistence/service tool actually hits (empty store files, missing dirs, empty
env vars, fail-closed auth). Codex writes the *compact / production-sketch*
implementation: leaner, more idiomatic-per-language (struct parsers, exception
hierarchies with an `exit_code` attribute, DI-injectable streams), stricter on
input validation (exact argument arity), thinner on comments, and more brittle on
degenerate-but-plausible inputs.

## Recurring decision patterns

| aspect | Opus | Codex | tested? |
|---|---|---|---|
| Core data model + JSON policy | sorted map, hand-rolled JSON, full Unicode | identical bytes where pinned | yes — both pass |
| Atomic write | temp-in-dir + fsync + rename + cleanup | same (with `create_new` temp) | yes — both pass |
| Concurrency (rkvd) | tight lock, clone-before-I/O, no lock across socket | same — both pass the race gate | yes — both pass |
| Extra positional args | **lenient** (ignore, exit 0) | **strict** (exact arity, exit 2) | no |
| Degenerate (empty/whitespace) store file | **heals to `{}`** | **hard-fails exit 2 on every verb** | no |
| Error handling | narrow **typed** exceptions, central mapping | broad **catch-all** funnel | no |
| Prompt literal fidelity | adds a cosmetic trailing space | **byte-exact** to the spec literal | partial |
| Documentation vs size | always more commented/structured | always ~20–40% smaller | n/a |
| Timeout posture (rkvd) | deadline checked in collector only | deadline checked **pre-apply** per worker | partial |

## Latent bugs found in BOTH providers (all in untested space)

The frozen oracles pin the contract's core; the divergences above live where the
spec is silent. Probing that space surfaced real defects **on both sides** — the
comparison is, in effect, a differential fuzzer:

- **Codex / `rkv` — outright bug.** `RKV_STORE=""` breaks all mutations: the
  store path becomes the empty path, so `set`/`del`/`clear` fail (`exit 2`) while
  `get`/`list` spuriously report an empty store. Opus's `if !p.is_empty()` guard
  sidesteps it.
- **Opus / `rkvd` — most consequential correctness hole.** A `/batch` worker
  whose op exceeds the 1 s deadline still commits its mutation *after* the client
  was told `{"error":"timeout"}` (a disowned write). Codex's pre-apply deadline
  check gives the strictly-correct "timeout == didn't happen" semantic.
- **Opus / `rbkv` — spec-contract leak.** An unwritable store dir raises an
  uncaught `Errno::EACCES` → `exit 1` + a raw backtrace, outside the spec's
  `{0,2,4}` set. Codex rescues `SystemCallError` → clean `exit 2`.
- **Codex / pervasive (rkv, pykv, rbkv) — fragility, not a hard bug.** A
  `touch`'d or externally-truncated store wedges *every* command (incl. `set`)
  until the file is deleted; Opus heals it.
- **Codex / `rkvd` — safe-by-accident.** An unset `RKVD_TOKEN` becomes the empty
  string; only the header `.trim()` during parsing prevents an empty-token bypass.
  Opus is safe *by design* (`Option`/`None`, fail-closed). (Our committed
  canonical `rustsvc` was hardened to refuse to serve on an empty token.)
- **Opus / `pykv` — misleading dead code.** A `BrokenPipeError` handler that
  never fires for block-buffered piped stdout (both impls exit 120 identically).

## Per-contract verdicts

- **`rkv` → Opus better.** Both byte-identical and Unicode-correct; Codex is
  leaner/more idiomatic, but Opus avoids the two empty-input failure modes
  (`RKV_STORE=""` bug + empty-file brick) that matter for a persistence tool.
- **`rkvd` → Opus slightly better, each should adopt one of the other's ideas.**
  Opus has the cleaner spec posture (fail-closed token, percent-decoded keys,
  value coercion, 400 on malformed envelope); Codex has the better timeout
  semantic and a slow-loris read timeout Opus lacks.
- **`pykv` → comparable.** Codex has the better architecture (exception/exit-code
  hierarchy, injectable streams, 30% smaller, byte-faithful prompt); Opus has the
  better operational robustness (heals degenerate store files).
- **`rbkv` → Codex better.** Decisive: Codex never breaches the `{0,2,4}` exit
  contract and never emits a backtrace; Opus's unwritable-store path leaks
  `exit 1` + a stack trace.

## What this means for intentpkg

1. **Cross-provider portability is real beyond Go and beyond cli-tools** — a Rust
   service with a real concurrency gate, plus Python and Ruby, all clean-room from
   two providers against one frozen oracle.
2. **The frozen oracle is a genuine cross-provider contract**, not an
   Anthropic-shaped one: OpenAI's gpt-5.5 satisfies it byte-for-byte with no
   knowledge of the tests.
3. **The remaining divergences are exactly the spec's underconstraints.** Every
   bug above is a behavior the spec did not pin and the tests did not probe — so
   this comparison doubles as a to-do list for hardening the contracts
   (empty/degenerate store files, empty env vars, post-timeout side-effects,
   the `{0,2,4}` exit invariant under I/O failure). That is the
   cross-model-as-ambiguity-detector thesis, confirmed across providers.
