# go stack adapter

> language conventions for Go targets, stated once so no domain file or
> stage skill restates them. domain files own *what* must be true; this
> file owns *how Go says it* — gate commands, the canonical test tree,
> the framework idiom, build/run shape, test naming. which gates fire,
> and when the race gate is mandatory, is the operator escalation
> matrix's call (`domains/operators.md`); the shared structural rules
> (project builds, no placeholder code, no hardcoded secrets) live in
> `domains/common.md`.

source: ground truth is the green goldens — `trials/multi/` (cli-tool,
concurrent, race-clean) and `trials/noteapi/` (service, subprocess-boot)
— plus the gate procedures the build-stage skills hardened after the sgx
and multi trial failures.

## compile gate

```
go vet ./...
```

run from the module root the test command executes — the **same** module
`tests/intent-map.yaml` references. a vet run against any other path
proves nothing about the frozen tests. the gate is self-evidencing:
paste the verbatim command and output; an unrun or unpasted gate fails
closed (the sgx trial's `ready`-on-a-non-compiling-suite is why).

## race gate

```
go test -race ./...
```

same module root. `go vet` cannot see a runtime data race — the multi
trial's frozen harness passed vet and failed `-race` — so when the spec
or its operators are concurrent, the race gate is the compile gate's
mandatory escalation (the when lives in `domains/operators.md`). a race
in a frozen test is a frozen-test defect, not a source-side fix.

## test tree

one canonical location: `e2e/` inside the module — `e2e/*_test.go`,
package `<name>_e2e`, run by `go test ./e2e/...`. the reviewed copy IS
the run copy; never a second `tests/` copy outside the module (the sgx
trial reviewed one tree and ran another — that gap is this rule).
`tests/intent-map.yaml` references the `e2e/` paths directly.

## framework

stdlib `testing` — no third-party assertion or mocking library.
conventions the goldens established:

- **`TestMain` is the build gate.** it runs
  `go build -o <tmpdir>/<name> .` against the module root (the parent of
  `e2e/`) and exits non-zero on failure, so a non-compiling
  implementation fails the suite before any test runs.
- tests exercise the **built binary**, never in-process calls into
  `main` — exit codes, stdout/stderr separation, and blocking behavior
  only exist at the process boundary.
- fake upstreams are `httptest.Server` instances; all test-side config
  and observation of a fake's handler goes through a mutex (the
  multi-trial race was exactly an unguarded config map).
- helpers (`run`, `assertExit`, `assertStatus`) carry operator scaffolds;
  `t.Helper()` on every one so failures point at the calling test.

## test naming

`Test_<intent_id>_<slug>` — the mangling rule: dashes in intent ids map
to underscores, since Go identifiers cannot carry them
(`multi-functional-003` → `Test_multi_functional_003_merges_responses_parallel`).
the slug is a short behavior hint; the intent id is the load-bearing
part — a failing trace must point straight at its intent.
measurement-only advisory tests (no threshold, never fail) take an
`advisory_` prefix — `Test_advisory_<intent_id>_<slug>` — so the
non-asserting nature is visible in the run output, not only in a comment.

## static checks

`go vet ./...` is the required floor. cheap extras the build stage runs
when available, never installing them to do so: `staticcheck ./...`
(whole-program issues vet misses) and `gofmt -l .` (must print nothing).
none of these substitutes for the race gate.

## build / run

- `go build ./...` at the module root is the structural compile check;
  `go build -o <name> .` produces the binary the tests exec.
- one `go.mod` per target repo; the `e2e/` tree lives **inside** that
  module (no nested module — vet and the test command must see one
  module). dependency pinning is `go.mod` + `go.sum`, committed.
- **services boot as subprocesses.** the test harness starts the real
  binary with `PORT=0` (the server picks a free port) and waits for a
  readiness line on stdout — `LISTENING <host:port>` — rather than
  sleeping; teardown kills the process. the noteapi golden is the
  reference shape. a spec'd fixed port is the exception, not the default
  — fixed ports flake under contention.
- cli-tools exec the binary per invocation with an explicit `Env`, so
  auth and config tests control exactly what the process sees.

## verified status

go is the only stack with green goldens; a new adapter carries no
verified claim until a green golden exists for it.
