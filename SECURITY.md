# Security policy

## Reporting a vulnerability

Report suspected vulnerabilities privately via **GitHub private security
advisories**: repository **Security** tab -> "Report a vulnerability". This is
the project's only disclosure channel — there is no security email address.
Private vulnerability reporting must be enabled by a maintainer in the
repository's Security settings before this channel is usable; if the button is
missing, open a minimal, non-sensitive public issue asking a maintainer to
enable it.

Include the version (`intentpkg version`), the verb and inputs, and a minimal
reproduction. We aim to acknowledge within a few days.

## Trust boundary — read before running on untrusted input

intentpkg has three distinct exposures. Understand all three before pointing it
at a repository, spec, or ledger you did not author.

### 1. The driver executes ledger-provided gate commands

`build`, `fidelity`, `drill`, and `repair` **execute** commands taken verbatim
from the target repository's ledger (`gates.compile`, `gates.test`, `gates.race`,
`review.compile_gate.command`) through the shell, in that repository's directory.
This is the same posture as running `make`, `go test`, or CI on a repo: a
malicious ledger can run arbitrary code as your user.

The driver enforces gate **ordering** and **anti-fabrication** (it re-executes
pasted evidence and compares exit status). It does **not** sandbox the commands.

**Run the executing verbs only on repositories and specs you trust, or inside a
sandbox** — a container, a VM, or a disposable CI runner. `verify` is also an
executing verb (it runs the regression suite, which re-executes ledger gate
commands) and is intended for maintainers/CI inside a checkout.

The non-executing verbs — `bundle`, `check`, `manifest` — do not shell out, so
they are safe to run on untrusted input **with respect to the driver's own
process**: they will not execute attacker-provided commands. That safety claim
does not extend past the driver's process boundary:

- `bundle` reads the spec/ledger and **emits attacker-controlled text
  verbatim** into the bundle files an LLM agent is then pointed at. An
  untrusted spec is untrusted input to whatever reads the bundle next, agent
  included — see exposure 3 below.
- Because on-disk corpus files win over the binary's embedded copy (so a
  checkout's `skills/`/`domains/` can be edited locally without a rebuild),
  running any verb from outside a trusted checkout — e.g. against a directory
  an attacker controls, or with a working directory/override pointed at one —
  can make the driver read that attacker's on-disk corpus instead of its own
  embedded, trusted one. Run non-executing verbs from a checkout you trust the
  layout of, same as the executing ones.

### 2. Source code is sent to your model provider

The pipeline's authoring stages run in an **LLM agent runtime you supply**.
DESCRIBE surveys the whole repository, and the role bundles carry your **source
code and tests to that model provider**. Running intentpkg is therefore a
data-egress decision: the provider's data-retention and training terms apply. Do
not run it on code you may not disclose to a third party.

### 3. Prompt injection of the write/exec agent

The spec, the ledger, and any on-disk corpus are **text an attacker can
influence**, and that text steers an LLM agent that has filesystem write and
shell exec on your repository (the same agent runtime that authors and repairs
code across the describe/test/build/evolve loop). A spec or ledger crafted to
contain instructions aimed at the agent — not at you — is a prompt-injection
vector with the same blast radius as the agent's own permissions: arbitrary
file writes and arbitrary command execution in your working tree.

Treat an untrusted spec or ledger the way you would treat untrusted code you
are about to build and run, not the way you would treat prose:

- Review it (`intentpkg check`, and a manual read) before ever opening the
  bundle in an agent session.
- Sandbox the agent itself — the same container/VM isolation recommended
  below for the executing verbs applies at least as strongly to the agent
  runtime, since the agent has a superset of the driver's own capabilities
  (it can write files and invoke tools beyond just running gate commands).
- Do not grant the agent runtime credentials or network access it doesn't
  need for the build gates in front of it.

### Redaction is not a sandbox

The driver's role-scoped bundles redact what each LLM context *should* see (e.g.
the reviewer bundle excludes the author's reasoning). This is reproducible bundle
generation for separation of concerns — it is **not** a security boundary against
an agent runtime that already has filesystem access to your repository, and it
is **not** a defense against prompt injection (exposure 3).

## Hardening recommendations

- Run `build`/`fidelity`/`drill`/`repair` — and the LLM agent runtime itself —
  in a container or VM with no credentials mounted and no network beyond what
  the build needs.
- Review a third-party `tests/intent-map.yaml`'s `gates.*` and
  `review.compile_gate.command` values, and the spec text itself, before
  opening the bundle in an agent or running any executing verb on it.
  `intentpkg check` does not execute and is safe for this first pass (see the
  process-boundary caveat above).
- In CI, do not run executing verbs against untrusted fork pull requests. This
  repository's own CI runs the non-executing checks against every fork PR, and
  runs the executing regression suite (`intentpkg verify`) only on pushes and
  same-repository PRs, on hosted GitHub-provided runners — see `.github/workflows/ci.yml`.

## Supply chain

The skills and domain corpus are embedded into the binary via `//go:embed`; when
run inside a checkout the on-disk corpus wins, and CI asserts the embedded copy
matches the on-disk one (a corpus-drift guard). The driver has **no third-party
Go dependencies** — `go.mod` carries no `require` block, stdlib only — which is
a verifiable, not just asserted, supply-chain claim: `go list -m all` returns
just the module itself, and `go build` fetches nothing from the network.
