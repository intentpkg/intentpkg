# intentpkg

> a project becomes a natural-language description plus a frozen test
> contract; an LLM rebuilds it from those two artifacts, on rails.

## what problem this solves

An LLM will happily hand you a working-looking program *and* a test suite that
passes — but nothing binds the two together. The spec lived in a prompt that got
thrown away; the tests were written by the same context that wrote the code, so
"it passes tests" proves almost nothing; and the next change quietly drifts from
whatever you thought you asked for. intentpkg replaces the throwaway prompt with
two durable artifacts — a natural-language spec and a *frozen* test contract —
and rebuilds the code from them on rails, so a build cannot report success unless
the frozen tests actually ran green and the code never touched its own rails.
**For you if** you want an LLM to build or evolve a small-to-medium project
against a contract you can read and re-check. **Not for you if** you cannot send
source to a model provider, need more than four stacks (Go/Rust/Python/Ruby), or
have a very large codebase.

## the shape

the developer-visible shape is three stages — **describe** (an existing repo
becomes `spec.md` plus the enumerated list of tests needed to rebuild it),
**test** (an LLM authors the full suite in whatever shape fits the stack, asks
only the questions that genuinely matter, an independent context reviews it,
and one manifest approval freezes it), **build** (a cheaper LLM implements the
spec against the frozen tests to green, unable to touch its own rails) — plus
**evolve**, the steady-state loop (one sentence in, one linked change set out).
the developer spends minutes and makes few decisions; the LLM carries the
heavy work; one thin tool makes the gates mechanical so neither can cheat.

## documentation

- **[the documentation site](https://intentpkg.github.io/intentpkg/)** — the
  rendered HTML reading versions of the guides and analyses (getting started, the
  Opus-vs-Codex cross-provider comparison, the cross-model/cross-provider matrix
  and clean-room audit, security, changelog). the same pages live under
  [`docs/`](docs/index.html) in-repo.
- **[`docs/reference.html`](docs/reference.html)** — the CLI reference (every
  verb, flag, and exit behaviour).
- **[`docs/ledger-format.html`](docs/ledger-format.html)** — the ledger format
  (`tests/intent-map.yaml`), field by field.
- **[`intentpkg.html`](intentpkg.html)** is the system documentation and design
  of record — stages, artifacts, gates, disciplines, evidence register, honest
  limits, and roadmap. start there.

## the words this uses

a small vocabulary, defined once:

- **intent** — one enumerated behaviour the project must have (e.g. "`done` on a
  missing id exits 4"). intents are listed in the ledger, one row each.
- **ledger** — the per-repo intent + gate manifest, `tests/intent-map.yaml`: the
  enumerated intents, the gate commands, and the freeze pins. one append-only
  file.
- **golden** — a pinned end-to-end reference trial that is kept permanently green
  (the ones under `trials/`).
- **oracle** — the frozen expected-output test fixture a build is graded against.
- **freeze / ratchet** — freezing is the one manifest approval that pins the
  spec and test hashes; the ratchet is the mechanical check that rejects any
  later edit whose hash no longer matches an approved pin, until the ledger
  records a matching change event.
- **clean-room** — a rebuild from the spec + bundle with **no** access to the
  frozen tests, used to show the contract (not a memorised test) drives the code.

## what's here

```
intentpkg/
├── intentpkg.html   the system documentation (design of record)
├── *.go, go.mod     the thin, judgment-free driver — a single stdlib-only Go
│                    binary (bundle/check/build/verify, evolve/drill/repair)
├── skills/          the three stage skills — describe.md, test.md, build.md —
│                    plus INVARIANTS.md (the bundled preamble) and skill-review.md
├── domains/         the corpus the pipeline consumes: common.md, operators.md,
│                    one file per domain (cli-tool/service/mcp-server),
│                    _stacks/{go,rust,python,ruby}.md (the stack adapters)
├── regression/      the skill-QA suite; regression/run.sh is the verifier
└── trials/          the empirical record: every green golden, the cross-model
                     matrix, and the failure cases the gates were built from
```

## install

Go (1.26+) on PATH is the only toolchain needed to build and run the driver — it
is a single stdlib-only Go binary. (Building a *target project* needs that
project's own toolchain — the goldens span Go, Rust/cargo, Python, and Ruby.)

```bash
# 1. install straight from source (puts `intentpkg` in $GOBIN)
go install github.com/intentpkg/intentpkg@latest

# 2. or download a prebuilt binary from the Releases page:
#    https://github.com/intentpkg/intentpkg/releases

# 3. or clone and build
git clone https://github.com/intentpkg/intentpkg && cd intentpkg
go build -o intentpkg .            # one self-contained binary (corpus embedded)
```

`verify` needs the `regression/` tree, so run it from inside a checkout even if
you installed the binary on your PATH.

## quickstart (from zero)

```bash
git clone https://github.com/intentpkg/intentpkg && cd intentpkg
go build -o intentpkg .            # one self-contained binary (corpus embedded)
./intentpkg verify                 # runs the whole suite — proves it green on your machine
./intentpkg check trials/tdo       # a real new-format trial: the artifact-chain linter (no LLM)
./intentpkg build trials/tdo       # the gate: re-executed review + compile + behavioral + freeze pins
```

## what a contract looks like

The artifacts are plain, readable, and *frozen* — an excerpt of a frozen
artifact cannot drift, so quoting one here is honest. From the real
[`trials/tdo/spec.md`](trials/tdo/spec.md) (a tiny task-list CLI):

```markdown
# tdo — a tiny task list CLI

a single-binary task list. tasks live in a JSON file (the path comes from the
`TDO_FILE` environment variable, defaulting to `tdo.json` in the working
directory). each task has an integer `id` (assigned in increasing order, never
reused), a `text` string, and a `done` boolean. structured JSON goes to stdout;
human diagnostics go to stderr.

### tdo > done

- path: done
- args: [id]
- idempotent: true
- text: sets the named task's `done` to true and exits 0. running it twice on
  the same id leaves identical state (idempotent). an id that does not exist is
  not_found (exit 4, message on stderr). a missing or non-integer id argument is
  a usage error (exit 2).
```

That prose becomes enumerated intents in the ledger
([`trials/tdo/tests/intent-map.yaml`](trials/tdo/tests/intent-map.yaml)) — one
row per behaviour, each pinned to the spec fields it came from:

```yaml
  - id: tdo-functional-006
    description: "done is idempotent: running it twice leaves identical state"
    category: functional
    tier: required
    source_fields: [commands.done.idempotent]
    operators_used:
      - is_idempotent: true
    interpretation_dependent: false
```

And the build gate is executed, not narrated — the strings below are the
driver's real output. A build refused because the review has not reached a
`ready` verdict:

```console
$ intentpkg build ./myapp          # review not yet at a ready verdict
build REFUSED — the review gate is not satisfied:
  ✗ review verdict is 'not_ready', need 'ready'

fix: run the TEST stage's review context to a `ready` verdict with an executed compile gate, or pass --no-review to record an explicit, audited exception (never a silent skip).
```

and, once the review lands `ready` and every gate re-executes green, the pass
(the driver then prints the next builder-bundle step):

```console
$ intentpkg build ./myapp          # after review lands ready; gates re-executed live
build gate PASSED for myapp
next: run the build skill in a builder context (a build-role bundle):
  intentpkg bundle myapp/spec.md --role build --out /tmp/myapp-build --target myapp
  # then point the builder agent at the bundle; it implements to green against the frozen tests.
```

## using it on your own project

The quickstart above proves the suite green on your machine. To run the
describe → test → build pipeline on **your** repository you need an LLM **agent
runtime** (e.g. Claude Code): the driver makes no model calls — it assembles
role-scoped bundles and enforces the gates, and the agent does the authoring.
`intentpkg describe`/`test` print the next bundle command; they do not write
spec.md or tests themselves.

See **[`GETTING_STARTED.md`](GETTING_STARTED.md)** for the end-to-end walkthrough
on a fresh repo, the per-stage model contract, the bring-your-own-API-key
requirement, an order-of-magnitude cost/time estimate, and the data-egress note
(your source and tests are sent to the model provider — see
[`SECURITY.md`](SECURITY.md)).

the corpus (`skills/`, `domains/`) is embedded in the binary via `//go:embed`,
so it runs detached; when run inside a checkout the on-disk corpus wins, so
editing a skill and re-bundling needs no rebuild (and CI asserts the embedded
copy matches the on-disk one). cross-compile for any OS/arch with the usual
`GOOS=… GOARCH=… go build`.

## the driver

the driver is a single stdlib-only Go binary that makes no judgments (no LLM
calls): it assembles role-scoped bundles, validates the artifact chain, and
enforces the gates the agent must not be trusted to enforce itself.

```bash
./intentpkg bundle trials/kv/spec.md --role build --out /tmp/kv   # role-scoped, redacted, deterministic
./intentpkg check  trials/kv                                       # artifact-chain linter (no LLM)
./intentpkg build  trials/kv                                       # the gate: refuses without a ready, re-executed review
./intentpkg verify                                                # regression + oracle manifest + bundle determinism
```

The build gate re-executes the review's pasted compile command and compares the
live exit status — a narrated gate over a non-compiling suite is refused
mechanically, not on the agent's word.

## trust boundary

`build`, `fidelity`, `drill`, and `repair` **execute** gate commands taken
verbatim from the target repo's ledger (`gates.compile/test/race`,
`review.compile_gate.command`) via the shell, in that repo's directory — the
same posture as running `make`, `go test`, or CI on a repository. run these
verbs only against specs/repos you trust, or inside a sandbox (container, VM, or
disposable CI runner). the driver enforces gate ordering and anti-fabrication;
it does not sandbox the gate commands it re-executes.

## evidence

claims live next to their checks; `regression/run.sh` re-runs the goldens and
prints the live count — prose here names kinds, not quantities.

- end-to-end green builds, legacy and new single-ledger format alike:
  `trials/kv/` (local CLI), `trials/multi/` (concurrent API CLI, under `-race`),
  `trials/noteapi/` (HTTP service, under `-race`), plus the new-format population
  `trials/tdo/` (cli-tool), `trials/httpd/` (service, under `-race`), and
  `trials/mcpcalc/` (mcp-server) — together exercising the full typed-operator
  vocabulary
- the at-scale reference: `trials/sgx/` — green as an at-scale *build* proof
  under its own `go test` harness (the regression suite runs it as
  `sgx-atscale`); its ledger predates the single-ledger format, so the new-format
  driver gates (`intentpkg check`/`build trials/sgx`) do not pass on it and the
  re-port to the new schema is roadmap. it is also the failure record the gates
  encode: a gate must be run, not narrated, and the reviewed test copy must be the
  run copy
- the evolution ratchet exercised for real: `trials/kv-evolution/` and
  `trials/tdo-evolve/` (the `evolve` loop, end-to-end)
- the extraction round-trip (existing code → spec): `trials/kv-extracted/`
  (the `fidelity` gate); test strength by mutation kill-score (`intentpkg drill`);
  the freeze's defect valve (`intentpkg repair`, `regression/cases/defect-valve/`)
- cross-model and cross-provider agreement: `trials/kv-xmodel/`,
  `trials/XMODEL-MATRIX.md`, `trials/counter-ab/`, the new-format cross-model
  cells `trials/tdo-haiku/`/`trials/httpd-haiku/`, and the cross-provider cells
  `trials/{kv,tdo}-gpt-5.{4,5}/` (OpenAI gpt-5.5/5.4 clean-room-pass the frozen
  Opus oracles); matrix round-one divergences show cross-model runs detect
  spec ambiguity
- the negative fixtures every run must reject:
  `regression/cases/test-review-rejects-broken/` (non-compiling suite),
  `regression/cases/racy-harness/` (passes `go test`, must fail `-race`), and
  `regression/cases/vacuous-test/` (passes against an empty stub — the
  stub-baseline escape)

## status

The describe/test/build factoring is landed and mechanically verified — the
regression suite is green and `intentpkg verify` passes. The new single-ledger
format is now exercised end-to-end across all three domains — `trials/tdo/`
(cli-tool), `trials/httpd/` (service, under `-race`), and `trials/mcpcalc/`
(mcp-server) — each authored, frozen, reviewed (contexts split across model
families), and built to green, with cross-model new-format cells (`tdo-haiku`,
`httpd-haiku`) passing the byte-identical frozen oracles. The legacy-format
goldens remain green under the new corpus and harness. See
[`intentpkg.html`](intentpkg.html#repo-today). `regression/run.sh` prints the
live pass count — prose here names kinds, not quantities.

## honest limits

derivation is LLM judgment (two runs may differ; drift is auditable, not
eliminated). the security floor is triage, not an audit. test quality is
bounded by the test-authoring model. cross-provider evidence now spans languages
and domains — OpenAI gpt-5.5/gpt-5.4 clean-room-pass `kv`/`tdo` (Go), and gpt-5.5
clean-room-passes the Rust cli, the Rust **service** (concurrent `/batch`), Python,
and Ruby contracts, all against byte-identical frozen Opus oracles
(`trials/*-gpt-5.*`); an Opus-vs-Codex comparison (`trials/OPUS-VS-CODEX.md`) shows
both providers satisfy the whole pinned surface and that the residual divergences
are spec underconstraints (it surfaced one latent bug on **each** side, in
untested space). every green reference is small; no scale tier is advertised without a
permanently green reference trial — all three domains now have one (the
mcp-server reference, `mcpcalc`, is a tools-only stdio server; resources,
prompts, SSE, and auth remain unexercised).
the driver is **stack-aware across Go, Rust, Python, and Ruby** — each has a green
golden built end-to-end through the pipeline and pinned in the suite
(`trials/rustcli`+`rustsvc`, `trials/pycli`, `trials/rubycli`); other languages
need a stack adapter (`domains/_stacks/<lang>.md`) plus driver support and a green
golden before they carry a verified claim. and the pipeline **sends your source
and tests to a third-party model provider** — running it is a data-egress
decision; see [`SECURITY.md`](SECURITY.md).
the full register, with mechanisms and pointers, is in
[`intentpkg.html`](intentpkg.html#honest-limits).

## versioning and compatibility

intentpkg is **pre-1.0**: while the version is `0.x`, a minor bump may include a
breaking change. the surfaces covered by that promise are the **CLI verbs and
flags**, the **ledger schema** (`tests/intent-map.yaml`), the **bundle layout**,
and the **embedded-corpus behaviour** (on-disk-wins, the embedded↔on-disk match).
any change to the ledger schema ships with a migration note in the changelog.

## license

the driver code (the Go binary) is **Apache-2.0** — see [`LICENSE`](LICENSE) and
[`NOTICE`](NOTICE). the documentation, the `skills/` + `domains/` corpus, and the specs, intent
ledgers, and tests in this repo are **CC-BY-4.0** — see
[`LICENSE-DOCS`](LICENSE-DOCS) (which also covers the historical `license: ISL`
frontmatter retained on frozen trial fixtures). code generated by an LLM from a
spec inherits that provider's terms.
</content>
</invoke>
