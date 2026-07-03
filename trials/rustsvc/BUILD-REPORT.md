# BUILD-REPORT — rustsvc (rkvd)

## Plan

The build stage task: replace the `501 Not Implemented` stub in `src/main.rs`
with a real implementation that makes all 10 frozen tests in `tests/rkvd_test.rs`
pass under `cargo test --quiet`, then verify `intentpkg build trials/rustsvc`
exits 0.

**Reading order:**
1. `domains/_stacks/rust.md` — gate commands, test tree, naming rules
2. `trials/tdo/tests/intent-map.yaml` — ledger schema reference
3. `trials/rustsvc/tests/intent-map.yaml` — the actual ledger
4. `trials/rustsvc/tests/rkvd_test.rs` — frozen tests (read-only)
5. `trials/rustsvc/spec.md` — the authoritative spec

**Implementation target (spec → code):**

- In-memory `HashMap<String, String>` behind `Arc<Mutex<>>` shared across threads
- HTTP/1.1 server hand-rolled over `std::net::TcpListener`, zero crates
- Auth: `Authorization: Bearer <RKVD_TOKEN>` on every route; 401 on any mismatch
- GET `/kv/{key}` → 200 raw body or 404
- PUT `/kv/{key}` → 201 (create) or 200 (update), body `{key, value, created}`
- DELETE `/kv/{key}` → 200 `{key, deleted:true, warning:"irreversible"}` or 404
- POST `/batch` → parse `{"ops":[...]}`, spawn one thread per op, merge results
  in request order, 1s deadline, timeout placeholder `{"error":"timeout"}`

## Cargo build evidence

```
cd trials/rustsvc && cargo build --quiet
exit=0
(clean)
```

## Cargo test evidence (= race gate evidence)

```
cd trials/rustsvc && cargo test --quiet

running 0 tests

test result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s


running 10 tests
..........
test result: ok. 10 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 1.00s

exit=0
```

The first `running 0 tests` block is the library crate (none; `rkvd` is a `[[bin]]`
only). The second block is the `tests/rkvd_test.rs` integration suite — 10/10 pass,
elapsed ~1s (dominated by the per-batch timeout test sleeping 1s).

## intentpkg build output

```
check rustsvc: tests/intent-map.yaml
  - ledger format: new (single-ledger schema)
  - intents: 10; test funcs: 10; oracle pins: 1
  - review verdict: ready
check OK
build gate PASSED for rustsvc
next: run the build skill in a builder context (a build-role bundle):
  intentpkg bundle rustsvc/spec.md --role build --out /tmp/rustsvc-build --target rustsvc
  # then point the builder agent at the bundle; it implements to green against the frozen tests.
exit=0
```

## Iteration notes

**Iteration 1:** Wrote full implementation in a single pass — HTTP/1.1 parser,
auth check, route dispatch, GET/PUT/DELETE handlers, `/batch` handler with
per-op threads, JSON escape helper, naive JSON parsers (no serde). Build passed
clean; all 10 tests green on the first run.

**Key implementation decisions:**

- `/batch` timeout: The deadline is `Instant::now() + 1s`. Each worker thread
  clamps its `sleep_ms` to `deadline - now` so it cannot sleep past the deadline.
  After the sleep it checks the deadline again before applying the op. The main
  thread then `join()`s all workers, which are already deadline-bounded.
  `handle.join()` after the sleep thread finishes is cheap — the thread exits
  quickly once it writes its timeout placeholder.

- JSON parsing: No serde (zero crate constraint). A recursive bracket scanner
  (`extract_json_object`) splits the `ops` array without a full parser. Field
  extraction (`parse_string_field`, `parse_number_field`) does shallow string
  scanning adequate for the flat ASCII bodies the tests send.

- Auth: The `check_auth` function only accepts `Authorization: Bearer <exact_token>`.
  A missing header, a `Basic` scheme, or a wrong token all fall through to the
  `false` branch → 401. The token is never reflected in any response body.

- `Content-Length` framing: The hand-rolled HTTP client in the test file reads
  to EOF (`read_to_end`), and the server sends `Connection: close`, so the client
  reads until the server closes the connection. No chunked encoding needed.

## Uncertainties for skill maintainers

1. **Thread join without timeout:** Rust's `thread::JoinHandle::join()` blocks
   indefinitely. The implementation relies on each worker thread being
   deadline-aware via the sleep clamp and the `Instant::now() > deadline` check
   before the op. If a worker were to block inside the store lock past the deadline
   (e.g. a bug causing deadlock), the batch handler would not escape within the
   1s budget. The concurrency stress test (test 010) does not inject any such
   pathology, so this is acceptable for the current scope; a production hardening
   would use a channel + `thread::spawn` + `recv_timeout`.

2. **Naive JSON parser:** The `extract_json_object` bracket scanner handles
   nested objects and string escapes but does not handle nested arrays, null, or
   number literals as field values (except `sleep_ms` which uses a digits-only
   scan). For the known-shape batch bodies the tests send this is adequate; a
   new test sending arrays-in-batch-body would break it.

3. **No `Content-Length` on responses to the test client:** The test client uses
   `read_to_end` (relying on `Connection: close`). The server sends
   `Content-Length` in the response header, which is redundant but correct. If a
   future test uses a keep-alive client it would need `Content-Length` to frame
   responses — which is already sent.

4. **Race gate re-run:** `intentpkg build` skips re-running the race gate when
   `review.race_gate.exit_status: 0` is already recorded. The live green run
   pasted into the ledger is the authoritative evidence. Maintainers should
   confirm the pasted output matches a fresh `cargo test --quiet` run.
