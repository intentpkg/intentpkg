# BUILD-REPORT: rustcli (rkv) — first Rust cli-tool golden

## Plan

The frozen oracle `tests/rkv_test.rs` drives 12 behavioral tests against the
real built binary (`env!("CARGO_BIN_EXE_rkv")`). The stub (`src/main.rs`)
exits 2 on every invocation. The task is to replace the stub with a real
implementation of `spec.md` that makes all 12 tests green.

Implementation approach:
1. Read the store path from `$RKV_STORE` (default: `rkv.json`).
2. Hand-roll a minimal JSON object serialiser + parser (zero third-party
   crates). Only `{"k":"v",...}` flat string maps are needed.
3. Implement each command: `version`, `set`, `get`, `del`, `list`, `clear`.
4. Atomic write: temp file in the same directory + `fs::rename`.
5. Exit codes: 0 success, 2 usage error, 4 not_found.
6. `clear` prompts on stderr (`clear all pairs? [y/N] `), reads one line
   from stdin; clears only on `y`; exits 0 either way.

## Compile gate evidence

```
$ cd trials/rustcli && cargo build --quiet
(clean — no output, exit 0)
```

## cargo test evidence

```
$ cd trials/rustcli && cargo test --quiet

running 0 tests

test result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s


running 12 tests
............
test result: ok. 12 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.02s
```

## intentpkg build evidence

```
$ ./intentpkg build trials/rustcli
check rustcli: tests/intent-map.yaml
  - ledger format: new (single-ledger schema)
  - intents: 12; test funcs: 12; oracle pins: 1
  - review verdict: ready
check OK
build gate PASSED for rustcli
next: run the build skill in a builder context (a build-role bundle):
  intentpkg bundle rustcli/spec.md --role build --out /tmp/rustcli-build --target rustcli
  # then point the builder agent at the bundle; it implements to green against the frozen tests.
exit=0
```

## Iteration notes

Single iteration:

- Wrote `src/main.rs` from scratch replacing the stub.
- `cargo build --quiet` passed immediately (clean, no warnings).
- `cargo test --quiet` passed on first run: 12/12 tests green.
- First `intentpkg build` failed because the ledger's
  `review.compile_gate.output` was empty string `""` — the driver treats `""`
  as missing evidence. Updated to `(clean)` (matching the tdo ledger
  convention).
- Second `intentpkg build` passed (exit 0).

No changes to frozen files (`tests/rkv_test.rs`, `spec.md`, or intent IDs).
The only files modified: `src/main.rs` (implementation), `tests/intent-map.yaml`
(compile_gate.output evidence field).

## Uncertainties for skill maintainers

1. **compile_gate.output convention for clean builds**: `cargo build --quiet`
   produces no stdout/stderr on a clean build. The driver rejects `output: ""`
   as missing evidence. The tdo ledger uses `(clean)` as a sentinel string.
   This works, but may be worth documenting in the Rust stack adapter or the
   test skill as the canonical placeholder for zero-output compile gates.

2. **Oracle hash pins vs. ledger edits**: the `review.compile_gate.output`
   field is part of the ledger (`tests/intent-map.yaml`), not a frozen oracle
   file (`tests/rkv_test.rs`). So updating it does not break the oracle sha256
   pin at `oracles[0].sha256`. This is the right split, but a builder context
   receiving a frozen ledger that has `output: ""` cannot green the build gate
   without editing the ledger — worth noting in the workflow docs.

3. **Race gate labelling**: the ledger marks `race_gate.triggered_by: "not
   triggered"` because rkv has no concurrent operators. The driver's race gate
   check (`cargo test --quiet`) is the same command as the test gate; both pass
   trivially via the same 12-test run. No separate stress test was needed.
