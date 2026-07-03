# Contributing to intentpkg

This is a solo-maintained, small project. Contributions are welcome, but the
gates are mechanical and non-negotiable — the same `intentpkg verify` that
gates a release gates a PR. Read this before opening one.

## The licensing contract (inbound = outbound)

By submitting a contribution you agree it is licensed the same as the path it
touches — no separate CLA, no relicensing step:

- **Driver code** (`*.go`, `go.mod`) — **Apache-2.0**, same as [`LICENSE`](LICENSE).
- **Docs, the `skills/` and `domains/` corpus, specs, intent ledgers, and
  tests** — **CC-BY-4.0**, same as [`LICENSE-DOCS`](LICENSE-DOCS).

If a single PR touches both (e.g. a stack adapter, which is corpus prose *and*
Go changes), each file is licensed by its own path — you don't need to pick
one license for the whole PR. See [`NOTICE`](NOTICE) for the full split.

Only submit work you have the right to license this way. Don't paste in code
or prose copied from a source with an incompatible license.

## The stack-adapter contract

Adding a language is the most visible extension point, so it's worth being
precise about what "supporting a stack" actually requires. **It is a code
change, not a markdown drop.** A `domains/_stacks/<lang>.md` file alone does
not make a stack real — the driver has to be able to act on it, and there has
to be a build that proves it works. Concretely, a new stack needs all four:

1. **`domains/_stacks/<lang>.md`** — the adapter itself: compile gate, race
   gate (if the ecosystem has one), the canonical test tree, the framework
   idiom, build/run shape, test naming. Model it on the existing adapters
   (`domains/_stacks/go.md`, `rust.md`, `python.md`, `ruby.md`) — domain files
   own *what* must be true, the stack adapter owns *how the language says it*.
2. **The Go changes that make the driver stack-aware** — `bundle.go`,
   `check.go`, and `gates.go` need to recognize the new stack's `stack:`
   value and drive its gate commands, test-tree conventions, and compile/race
   detection. A prose adapter the driver can't act on isn't support.
3. **Drill/repair assertion support, ideally** — `diff.go`'s assertion-line
   detection (used by the defect valve and mutation scoring) should recognize
   the new language's assertion idioms where practical. Not always possible
   for every ecosystem, but don't skip it without a reason.
4. **One end-to-end green golden trial**, built through the real pipeline
   (describe → test → build), with its oracle pinned into the regression
   suite (`regression/run.sh`) the same way the existing goldens are
   (`trials/rustcli`, `trials/pycli`, `trials/rubycli`, etc.).

**No language carries a verified claim without a green golden.** If you can
only do part of this, open an issue first (use the stack-adapter template) —
partial adapters are useful to discuss, but they don't land as "N stacks
supported" in the docs until all four pieces are green.

## The local merge gate

CI runs the same executing suite you should run locally before opening a PR:

```bash
go build -o intentpkg . && ./intentpkg verify
```

This must be green. `./intentpkg verify` executes ledger gate commands from
the in-repo trials (compile, test, race where applicable) — it's the same
mechanism the driver uses on real projects, run against this repo's own
fixtures. If it's red, the PR isn't ready, regardless of how the individual
diff reads.

**`trials/**` are frozen freeze-artifacts.** Each trial's `spec.md`,
`tests/intent-map.yaml`, and reviewed test tree are pinned by content hash —
that's the whole point of the freeze ratchet. Don't hand-edit an existing
trial to "fix" it; a broken trial is either a real defect (open an issue) or
needs a new trial. The one exception is adding a **new** trial for a stack
adapter or a golden you're contributing — that's additive, not an edit to a
frozen one.

## Reporting a bug / proposing a change

- **Bugs** — use the bug report issue template. Include `intentpkg version`,
  the verb you ran, your OS and Go version, and — if the driver executed
  something — the actual command output. "It doesn't work" without the
  re-executed evidence is hard to act on; this project's whole ethos is
  evidence over adjectives, and that applies to bug reports too.
- **New stack adapters** — use the stack-adapter issue template and read the
  contract above first.
- **Everything else** (docs, driver behavior, a new gate) — open an issue
  describing the problem before sending a large PR; small fixes (typos,
  broken links, obvious bugs with a one-line fix) can go straight to a PR.

## Code style

- **`gofmt`** — run it, don't hand-format. `gofmt -l .` should be empty.
- **stdlib-only, no exceptions.** The driver has zero third-party Go
  dependencies (see `go.mod`) — this is a hard invariant, not a preference. A
  PR that adds an entry to `go.sum` will be closed, not debated. If a task
  seems to need a dependency, it needs a different approach.
- Match the existing tone in comments and docs: plain, declarative, no
  adjectives standing in for evidence. If you assert something works, point
  at the check that proves it.

## Commit / PR expectations

- Keep commits scoped and the message focused on *why*, not a restatement of
  the diff.
- One logical change per PR where reasonable — a stack adapter, a bug fix, a
  docs fix are separate PRs unless they're genuinely coupled.
- Fill in the PR template: it's the same checklist as this document, kept
  short on purpose.
- Don't rewrite history on a PR after review has started unless asked to.

## Support and maintenance

This project is maintained solo, best-effort. There's no SLA on issues or
PRs. If something is broken or you have a question, open an issue (use the
`question` label for the latter, or Discussions if it's enabled on the
repo) — response time varies with the maintainer's availability, not the
issue's urgency.
