## What and why

<!-- One or two sentences: what changes, and why. -->

## Checklist

- [ ] `go build -o intentpkg . && ./intentpkg verify` passes locally, green.
- [ ] No third-party Go dependencies added (`go.mod`/`go.sum` unchanged, or
      there's a good reason discussed in an issue first — stdlib-only is a
      hard invariant).
- [ ] `trials/**` are untouched, **or** this PR adds a new trial with a green
      build and a pinned oracle in the regression suite (existing frozen
      trials are never hand-edited — see `CONTRIBUTING.md`).
- [ ] Docs updated if behavior, a verb, or a gate changed (`README.md`,
      `GETTING_STARTED.md`, `intentpkg.html`, `docs/`, as applicable).
- [ ] I understand this contribution is licensed per path — Apache-2.0 for
      `*.go`, CC-BY-4.0 for docs/`skills/`/`domains/`/specs/tests — per
      `CONTRIBUTING.md`.

## Notes for the reviewer

<!-- Anything non-obvious: design tradeoffs, things you're unsure about,
     follow-up work you intentionally left out. -->
