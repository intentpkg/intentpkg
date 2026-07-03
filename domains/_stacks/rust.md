# rust stack adapter

> language conventions for Rust targets, stated once so no domain file or
> stage skill restates them. domain files own *what* must be true; this
> file owns *how Rust says it* — gate commands, the canonical test tree,
> the framework idiom, build/run shape, test naming. which gates fire, and
> when the race gate is mandatory, is the operator escalation matrix's call
> (`domains/operators.md`); the shared structural rules (project builds, no
> placeholder code, no hardcoded secrets) live in `domains/common.md`.

source: ground truth is the green Rust goldens — `trials/rustcli/` (cli-tool,
exit-code + destructive-confirm) and `trials/rustsvc/` (service, concurrent
`/batch` fan-out). a new domain or stack carries no verified claim until a
green golden exists for it.

ledger stamp: a Rust trial's `tests/intent-map.yaml` MUST set the top-level
`stack: rust` (the driver's completeness check is stack-aware and defaults to
Go otherwise) and `suite.tree: tests`.

## compile gate

```
cargo build --quiet
```

run from the crate root (the dir with `Cargo.toml`) — the **same** crate the
test command runs in, the one `tests/intent-map.yaml` references via
`module_root`. a build against any other path proves nothing about the frozen
tests. the gate is self-evidencing: paste the verbatim command and output; an
unrun or unpasted gate fails closed.

## race gate

```
cargo test --quiet
```

Rust's type system precludes *data* races in safe code (`Send`/`Sync` +
borrow-checking — shared mutable state across threads does not compile without
a lock), so there is no `-race` instrumentation to run. the race gate's job
here is *logical* races: a concurrency **stress** integration test that drives
the concurrent path (e.g. many threads hammering `/batch`) and asserts an
invariant no interleaving may break (no lost update, no panic, no partial
write). that stress test is part of the suite, so `cargo test` IS the race
gate; when the spec's operators are concurrent (`merges_responses`,
`tolerates_partial_failure`, `times_out_in`) the race gate is mandatory and its
executed evidence must be pasted into the review block.

## test tree

one canonical location: `tests/` inside the crate — Cargo's integration-test
dir, where each `tests/*.rs` is compiled as its own black-box crate that can
only see the public surface and the built binary. the reviewed copy IS the run
copy; never a second copy outside the crate. `tests/intent-map.yaml` references
the `tests/*.rs` paths directly, and `suite.tree: tests`.

> note: `tests/intent-map.yaml` is data, not a test crate — Cargo ignores
> non-`.rs` files in `tests/`, so the ledger lives there beside the oracles
> without becoming a compile target.

## framework

stdlib test harness — `#[test]` functions, no external assertion or mocking
crate. conventions the goldens establish:

- tests exercise the **built binary**, never in-process calls into the crate's
  internals — exit codes, stdout/stderr separation, and blocking behavior only
  exist at the process boundary. Cargo hands the integration test the binary
  path via `env!("CARGO_BIN_EXE_<name>")`.
- **services boot as subprocesses.** the harness starts the real binary with
  `PORT=0` (the server picks a free port) and waits for a readiness line on
  stdout — `LISTENING <host:port>` — rather than sleeping; teardown kills the
  child. the `rustsvc` golden is the reference shape. a fixed port flakes under
  contention and is the exception, not the default.
- the HTTP surface is hand-rolled over `std::net::TcpListener` — no web
  framework, dependency-free, mirroring the stdlib-only ethos (and keeping
  `cargo build` offline and fast).
- helpers carry operator scaffolds (`run`, `assert_status`, a server guard with
  `Drop` that kills the child); they must NOT be named `test*` (the completeness
  check counts every `fn test…` as an intent test).

## test naming

`test_<intent_id>_<slug>` — the mangling rule: dashes in intent ids map to
underscores (`rustcli-functional-003` →
`test_rustcli_functional_003_rm_prompts_before_delete`). the slug is a short
behavior hint; the intent id is the load-bearing part — a failing trace must
point straight at its intent. snake_case `test_` is the Rust convention (the
driver's stack-aware check keys on it); measurement-only advisory tests take a
`test_advisory_<intent_id>_…` name.

## static checks

`cargo build --quiet` is the required floor (warnings-as-signal: the build
stage runs `cargo build` and treats new warnings as a punch-list item). cheap
extras the build stage runs when available, never installing them to do so:
`cargo clippy -- -D warnings` and `cargo fmt --check`. none substitutes for the
race gate.

## build / run

- `cargo build` at the crate root is the structural compile check and produces
  `target/debug/<name>`, the binary the tests exec.
- one `Cargo.toml` per target crate; `[[bin]]` (or `src/main.rs`) names the
  binary, and `tests/` lives **inside** that crate (Cargo's integration-test
  convention — no nested workspace). dependency pinning is `Cargo.toml` +
  `Cargo.lock`, committed; the goldens use **zero** third-party crates.
- **cli-tools** exec the binary per invocation with an explicit env, so auth
  and config tests control exactly what the process sees.
- **services** boot as a subprocess with `PORT=0` + the `LISTENING` readiness
  line; the concurrency stress test reuses one booted server across threads.

## verified status

Rust is verified: `trials/rustcli/` (cli-tool) and `trials/rustsvc/` (service,
concurrent `/batch` — race gate) are green under `intentpkg build` and pinned in
the regression suite (`regression/oracles.sha1`, run as `polyglot:rust:*`).
