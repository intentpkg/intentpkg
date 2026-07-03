# Getting started with intentpkg

This is the end-to-end runbook for using intentpkg on **your own** project. The
[`README`](README.md) proves the suite green; this document takes a real
repository from `describe` to a green `build`.

> **The one thing to understand first.** The `intentpkg` binary is a thin,
> judgment-free driver. It makes **no model calls**. It assembles role-scoped
> bundles, validates the artifact chain, and enforces the gates. The actual
> work — surveying your repo, writing `spec.md`, authoring and reviewing the
> tests, implementing to green — is done by an **LLM agent runtime** you supply,
> reading the skills the driver bundles. `intentpkg describe`/`test` print the
> next command; they do not author anything.

## Prerequisites

- **Go 1.26+** on `PATH` — the only toolchain the driver itself needs (it is a
  single stdlib-only binary). Your target project also needs its own toolchain;
  the driver is stack-aware and has green goldens for **Go, Rust, Python, and
  Ruby** (see Scope below).
- **An LLM agent runtime** that can read a directory of files and edit your repo.
  The pipeline is developed against **[Claude Code](https://claude.com/claude-code)**;
  the cross-provider trials also use OpenAI's `codex` CLI. Any agent that can read
  the bundled skills and write files works — this is the "agent is the runtime"
  design.
- **A model-provider API key** — bring your own. intentpkg calls no API itself;
  your agent runtime authenticates to its provider. No key is stored or read by
  the driver.

### Cost, time, and data — read before you run

- **Data egress.** DESCRIBE surveys your whole repository, and the bundles carry
  your **source code and tests to your model provider**. Running intentpkg is a
  data-handling decision: the provider's data-retention terms apply. Do not run
  it on code you may not send to a third party. See [`SECURITY.md`](SECURITY.md).
- **Cost/time (order of magnitude).** A small project (a CLI like the `tdo`
  trial, ~10–20 intents) is minutes of wall-clock and a handful of model calls
  across the four contexts. A large surface (the `sgx` trial, ~97 intents) is
  more — plan for the strong-model author/reviewer being the dominant cost. These
  are estimates, not guarantees; your runtime and model choice dominate.
- **Trust boundary.** `build`, `fidelity`, `drill`, and `repair` **execute** gate
  commands taken verbatim from the target repo's ledger, via the shell, in that
  repo's directory. Run them only on repos you trust, or inside a sandbox. See
  [`SECURITY.md`](SECURITY.md).

## The per-stage model contract

intentpkg's default is a **two-LLM split** across four contexts. You choose the
models in your agent runtime; the driver only redacts what each context may see.

| stage / context | recommended model | why |
|---|---|---|
| DESCRIBE (author) | a strong model | extraction + threat-floor judgment is the hardest step |
| TEST (author) | a strong model | the suite's quality is bounded by this model |
| TEST (reviewer) | a **different family** | independent eyes catch the author's blind spots; redaction is enforced |
| BUILD (builder) | a cheaper model | it implements to the frozen contract it cannot change |

## Install

```bash
git clone https://github.com/intentpkg/intentpkg && cd intentpkg
go build -o intentpkg .          # one self-contained binary (corpus embedded)
go install .                     # optional: put `intentpkg` on $PATH
intentpkg version
```

## The walkthrough — onboard an existing repo

Assume your project is at `~/code/myapp` (a Go project). Run the driver from the
intentpkg checkout (so `verify`/the corpus resolve), and point it at your repo.

### 1. DESCRIBE — repo → spec + intent ledger

```bash
intentpkg describe ~/code/myapp
# prints: intentpkg bundle ~/code/myapp --role author --out /tmp/myapp-author
intentpkg bundle ~/code/myapp --role author --out /tmp/myapp-author
```

Now open `/tmp/myapp-author/` in your agent runtime and tell it: *"Read
`MANIFEST.md`, then `skills/INVARIANTS.md`, then `skills/describe.md`, and run the
DESCRIBE stage against `~/code/myapp`."* The **agent** classifies the domain,
writes `~/code/myapp/spec.md`, enumerates the intents into
`~/code/myapp/tests/intent-map.yaml`, walks the security floor, and runs the
extraction-fidelity round-trip. You answer at most one batched question round.

At this point eyeball `~/code/myapp/spec.md`. (`intentpkg check` is the full
ledger↔suite gate, but it expects a `Test_<intent_id>` per intent — which do not
exist until TEST freezes the suite — so run it in step 2, not here; at the
describe stage it will report the tests as missing, which is expected.)

### 2. TEST — author the suite, then freeze it

```bash
intentpkg test ~/code/myapp        # prints the test + review bundle commands
intentpkg bundle ~/code/myapp/spec.md --role test   --out /tmp/myapp-test
intentpkg bundle ~/code/myapp/spec.md --role review --out /tmp/myapp-review
```

Run the **test** bundle in your agent runtime (author context): it builds the
suite in the canonical in-module test tree, runs the stub-baseline check, and
writes the ledger. Then run the **review** bundle in a **fresh, different-family
context** (the bundle physically excludes the author's reasoning): it gates the
suite on executed compile/race evidence and returns `ready` or `not_ready`.

Approving the one-page manifest **is the freeze**:

```bash
intentpkg manifest ~/code/myapp    # the one-line-per-intent surface + its sha256
```

With the suite frozen, the artifact chain now checks clean (no model, deterministic):

```bash
intentpkg check ~/code/myapp       # ledger↔suite completeness, freeze pins, ratchet
```

### 3. BUILD — implement to green (the gate)

```bash
intentpkg build ~/code/myapp
```

`build` refuses to start without a `ready`, evidenced review block, re-executes
the compile gate live, runs the **full** frozen suite (race-first on concurrent
specs), and verifies the freeze pins. Hand the **build** bundle
(`--role build`) to a cheaper model to implement against the frozen tests; it
cannot touch its own rails. On green you read one STATUS line.

### 4. EVOLVE — steady state

```bash
# edit spec.md (or describe the change in a sentence), then:
intentpkg evolve ~/code/myapp
```

`evolve` sequences the mechanical gates (check → build) and assembles one
reviewable change set. **A bare manual edit to `spec.md` changes its hash, and the
ratchet — run by `check` at step `[1/4]` — rejects it** until the ledger records a
matching `change_event` re-pinning `spec_sha256` (and `manifest_sha256` if the
tests changed). That re-pinning, together with the re-derivation and test
regeneration in step `[2/4]`, is an LLM handoff your agent runtime performs — the
driver prints the bundle commands; it does not author. Commit your repo first so
the change set can capture a real diff.

## Verbs at a glance

```
intentpkg help                 full usage
intentpkg bundle … --role R    assemble a role-scoped, redacted, deterministic bundle
intentpkg check  <repo>        artifact-chain linter (no model)
intentpkg manifest <repo>      the freeze manifest + its sha256
intentpkg build  <repo>        compile + behavioral + race + freeze gate (executes)
intentpkg fidelity <repo>      extraction round-trip measurement (executes)
intentpkg evolve <repo>        sequence the steady-state loop (executes build)
intentpkg drill  <repo>        mutation kill-score for test strength (executes)
intentpkg repair <repo> …      the frozen-test defect valve (executes)
intentpkg verify               the regression suite (run inside a checkout)
```

## Scope and limits (v1)

- **Four stacks verified.** Go, Rust, Python, and Ruby each have a green golden
  built end-to-end and pinned in the suite (`trials/tdo`, `trials/rustcli` +
  `rustsvc`, `trials/pycli`, `trials/rubycli`). Adding a fifth is **not** just a
  corpus drop-in: a new language needs its stack adapter
  (`domains/_stacks/<lang>.md`, the gate commands / test tree / naming) **and** a
  driver change — the language-aware completeness check (`check.go`), the bundler's
  adapter shipping (`bundle.go`), the gate execution (`gates.go`), and
  `drill`/`repair`'s mutation support all key off the ledger's top-level `stack:`
  field. So supporting a language is a code change plus a green golden, not a
  Markdown file alone; `stack:` selects the convention once both exist.
- **Small references.** Each domain (cli-tool / service / mcp-server) has one
  permanently green reference trial; the mcp-server one is a tools-only stdio
  server. The honest register is in [`intentpkg.html`](intentpkg.html#honest-limits).
- **The driver does not sandbox** the gate commands it re-executes; see
  [`SECURITY.md`](SECURITY.md).
