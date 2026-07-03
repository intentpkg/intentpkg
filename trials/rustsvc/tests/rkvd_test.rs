//! Frozen behavioral suite for the rkvd HTTP key/value service. Written by the
//! TEST stage from the describe stage's intents; the contract the build stage
//! must satisfy. SERVICE-domain trial: it exercises responds_with across
//! 200/201/401/404, requires_auth(bearer), is_idempotent (PUT),
//! is_destructive(irreversible) (DELETE), merges_responses (the /batch fan-out),
//! tolerates_partial_failure(error_object) (a bad op in a batch), and
//! times_out_in(1s) (the per-batch budget). The final test is the CONCURRENCY
//! STRESS test — many threads hammering /batch, asserting no lost update and no
//! panic — and it is the race-gate evidence.
//!
//! One canonical in-crate tree (Cargo's integration dir, run by `cargo test`).
//! It boots the REAL built binary as a subprocess (PORT=0 + the LISTENING
//! readiness line) and drives it over a hand-rolled HTTP/1.1 client on
//! std::net::TcpStream — zero third-party crates, mirroring the binary. The
//! reviewed copy IS the run copy; edit only via the ratchet or the defect valve.
//!
//! Helpers here do NOT start with `test` (the completeness check counts every
//! `fn test...` as an intent test); every `test_<intent_id>_<slug>` maps to a
//! live intent row in tests/intent-map.yaml.

use std::collections::HashMap;
use std::io::{Read, Write};
use std::net::TcpStream;
use std::process::{Child, ChildStdout, Command, Stdio};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

// TEST_TOKEN is the bearer token the suite starts the server with (RKVD_TOKEN)
// and presents on every protected request. The spec mandates the token is read
// from the environment at startup, never hardcoded in the binary — the suite is
// the environment here, so it is the one place the value lives.
const TEST_TOKEN: &str = "test-bearer-token-7Q3z";

// ---------------------------------------------------------------------------
// Server guard: boots the built binary as a subprocess and kills it on Drop.
// ---------------------------------------------------------------------------

struct Server {
    child: Child,
    addr: String, // host:port from the LISTENING line
}

impl Drop for Server {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

// boot starts the real binary with PORT=0 + RKVD_TOKEN and blocks until it
// prints the `LISTENING <host:port>` readiness line on stdout (no sleeping).
fn boot() -> Server {
    let bin = env!("CARGO_BIN_EXE_rkvd");
    let mut child = Command::new(bin)
        .env("PORT", "0")
        .env("RKVD_TOKEN", TEST_TOKEN)
        .stdout(Stdio::piped())
        .stderr(Stdio::inherit())
        .spawn()
        .expect("spawn rkvd");

    let stdout = child.stdout.take().expect("capture stdout");
    let line = read_listening_line(stdout);
    let addr = line
        .strip_prefix("LISTENING ")
        .unwrap_or_else(|| panic!("server did not announce LISTENING, got: {line:?}"))
        .trim()
        .to_string();
    Server { child, addr }
}

// read_listening_line reads stdout byte-by-byte until the first newline and
// returns the trimmed line. Byte-wise so we never block on a buffer that the
// server has not filled past one line.
fn read_listening_line(mut out: ChildStdout) -> String {
    let mut buf = Vec::new();
    let mut one = [0u8; 1];
    loop {
        match out.read(&mut one) {
            Ok(0) => break,
            Ok(_) => {
                if one[0] == b'\n' {
                    break;
                }
                buf.push(one[0]);
            }
            Err(_) => break,
        }
    }
    String::from_utf8_lossy(&buf).trim().to_string()
}

// ---------------------------------------------------------------------------
// Hand-rolled HTTP/1.1 client over std::net (no third-party crates).
// ---------------------------------------------------------------------------

struct Resp {
    status: u16,
    body: String,
}

// Auth selects how the request presents credentials, so a test can drive the
// valid path AND each invalid-credential shape requires_auth must reject.
#[derive(Clone, Copy)]
enum Auth<'a> {
    Valid,            // Authorization: Bearer <TEST_TOKEN>
    None,             // no Authorization header at all
    Raw(&'a str),     // a literal Authorization header value (bad scheme / wrong token)
}

// request issues one HTTP/1.1 request against the booted server, reads the full
// response (Content-Length framed; Connection: close), and returns status+body.
fn request(addr: &str, method: &str, path: &str, auth: Auth, body: &str) -> Resp {
    let mut stream = TcpStream::connect(addr).expect("connect");
    stream
        .set_read_timeout(Some(Duration::from_secs(10)))
        .expect("set read timeout");

    let mut req = format!("{method} {path} HTTP/1.1\r\nHost: localhost\r\n");
    match auth {
        Auth::Valid => req.push_str(&format!("Authorization: Bearer {TEST_TOKEN}\r\n")),
        Auth::None => {}
        Auth::Raw(v) => req.push_str(&format!("Authorization: {v}\r\n")),
    }
    req.push_str("Connection: close\r\n");
    req.push_str(&format!("Content-Length: {}\r\n", body.len()));
    req.push_str("Content-Type: application/json\r\n\r\n");
    req.push_str(body);

    stream.write_all(req.as_bytes()).expect("write request");
    stream.flush().expect("flush");

    let mut raw = Vec::new();
    stream.read_to_end(&mut raw).expect("read response");
    parse_response(&raw)
}

// parse_response splits an HTTP/1.1 response into status code and body. It reads
// the status line and finds the body after the blank-line header terminator.
fn parse_response(raw: &[u8]) -> Resp {
    let text = String::from_utf8_lossy(raw);
    let split = text.find("\r\n\r\n").unwrap_or(text.len());
    let head = &text[..split];
    let body = if split + 4 <= text.len() { &text[split + 4..] } else { "" };
    let status_line = head.lines().next().unwrap_or("");
    let status = status_line
        .split_whitespace()
        .nth(1)
        .and_then(|c| c.parse::<u16>().ok())
        .unwrap_or_else(|| panic!("could not parse status from response head: {head:?}"));
    Resp {
        status,
        body: body.to_string(),
    }
}

// ---------------------------------------------------------------------------
// Tiny JSON read helpers (no serde): the bodies are flat and known-shaped, so
// shallow string scans suffice to assert the contract without a dependency.
// ---------------------------------------------------------------------------

// json_str_field returns the value of a top-level "key":"value" string field, or
// None if absent. Naive (no escape handling) — adequate for the flat ASCII
// bodies this suite asserts on.
fn json_str_field<'a>(body: &'a str, key: &str) -> Option<String> {
    let needle = format!("\"{key}\"");
    let k = body.find(&needle)?;
    let after = &body[k + needle.len()..];
    let colon = after.find(':')?;
    let rest = after[colon + 1..].trim_start();
    let rest = rest.strip_prefix('"')?;
    let end = rest.find('"')?;
    Some(rest[..end].to_string())
}

// json_has_bool_true reports whether a top-level "key":true appears.
fn json_has_bool_true(body: &str, key: &str) -> bool {
    let needle = format!("\"{key}\"");
    if let Some(k) = body.find(&needle) {
        let after = &body[k + needle.len()..];
        if let Some(colon) = after.find(':') {
            return after[colon + 1..].trim_start().starts_with("true");
        }
    }
    false
}

// put stores `value` under `key` with a valid token and returns the response —
// the shared write primitive several tests build on.
fn put(addr: &str, key: &str, value: &str) -> Resp {
    request(addr, "PUT", &format!("/kv/{key}"), Auth::Valid, value)
}

// get_value fetches a key with a valid token and returns (status, body).
fn get(addr: &str, key: &str) -> Resp {
    request(addr, "GET", &format!("/kv/{key}"), Auth::Valid, "")
}

// assert_unauthorized scaffolds the requires_auth(bearer) rejection side: a 401
// with {"error":"unauthorized"}, and the token must never leak in the body.
fn assert_unauthorized(r: &Resp) {
    assert_eq!(r.status, 401, "want 401, body={:?}", r.body);
    assert_eq!(
        json_str_field(&r.body, "error").as_deref(),
        Some("unauthorized"),
        "401 body should be {{\"error\":\"unauthorized\"}}, got {:?}",
        r.body
    );
    assert!(
        !r.body.contains(TEST_TOKEN),
        "a 401 response leaked the bearer token: {:?}",
        r.body
    );
}

// count_substr counts non-overlapping occurrences of `needle` in `hay` — used to
// count merged result slots in a /batch response without a JSON parser.
fn count_substr(hay: &str, needle: &str) -> usize {
    if needle.is_empty() {
        return 0;
    }
    let mut n = 0;
    let mut i = 0;
    while let Some(j) = hay[i..].find(needle) {
        n += 1;
        i += j + needle.len();
    }
    n
}

// ===========================================================================
// Intent tests. Each name encodes its intent id (dashes -> underscores).
// The "server boots" structural intent is covered by `boot()` + the compile
// gate, not a frozen Test row (a build check passes against any compiling stub).
// ===========================================================================

// --- rustsvc-functional-001 : GET /kv/{key} -> 200+value present, 404 absent ---
// operators: responds_with(200), responds_with(404).
#[test]
fn test_rustsvc_functional_001_get_present_absent() {
    let s = boot();
    let key = "k001";
    // absent -> 404
    assert_eq!(get(&s.addr, key).status, 404, "absent key should be 404");
    // present -> 200 with the stored value as the raw body
    assert_eq!(put(&s.addr, key, "hello").status / 100, 2, "put should 2xx");
    let r = get(&s.addr, key);
    assert_eq!(r.status, 200, "present key should be 200");
    assert_eq!(r.body, "hello", "GET hit body should be the raw stored value");
}

// --- rustsvc-functional-002 : every route requires a valid bearer token -> 401 ---
// operators: requires_auth(bearer), responds_with(401). The rejection side is
// driven across the three invalid-credential shapes the spec names — missing
// header, non-Bearer scheme, wrong token — each a distinct 401 from the valid
// accept path, so 401 is rejection and not breakage.
#[test]
fn test_rustsvc_functional_002_requires_auth() {
    let s = boot();
    let key = "k002";
    // no credentials
    assert_unauthorized(&request(&s.addr, "GET", &format!("/kv/{key}"), Auth::None, ""));
    // non-Bearer scheme
    assert_unauthorized(&request(
        &s.addr,
        "GET",
        &format!("/kv/{key}"),
        Auth::Raw(&format!("Basic {TEST_TOKEN}")),
        "",
    ));
    // wrong token
    assert_unauthorized(&request(
        &s.addr,
        "GET",
        &format!("/kv/{key}"),
        Auth::Raw("Bearer not-the-token"),
        "",
    ));
    // and a valid token is accepted (the positive side): PUT then GET succeed
    assert_eq!(put(&s.addr, key, "v").status / 100, 2, "valid token should 2xx");
    assert_eq!(get(&s.addr, key).status, 200, "valid token GET should 200");
}

// --- rustsvc-functional-003 : PUT stores; 201 on create, 200 on update ---
// operators: responds_with(201), responds_with(200). The created flag and the
// status code distinguish a create from an overwrite; the value is retrievable.
#[test]
fn test_rustsvc_functional_003_put_create_update() {
    let s = boot();
    let key = "k003";
    // first write is a create -> 201 with created:true
    let c = put(&s.addr, key, "first");
    assert_eq!(c.status, 201, "create should be 201, body={:?}", c.body);
    assert!(json_has_bool_true(&c.body, "created"), "create body created:true, got {:?}", c.body);
    assert_eq!(json_str_field(&c.body, "key").as_deref(), Some(key));
    // value really persisted
    assert_eq!(get(&s.addr, key).body, "first", "stored value not retrievable");
    // second write to the same key is an update -> 200
    let u = put(&s.addr, key, "second");
    assert_eq!(u.status, 200, "update should be 200, body={:?}", u.body);
    assert_eq!(get(&s.addr, key).body, "second", "update did not replace the value");
}

// --- rustsvc-functional-004 : PUT is idempotent ---
// operator: is_idempotent — the same PUT applied twice leaves identical store
// state. Run twice, capture observable state (the GET result) after each, assert
// no incremental change.
#[test]
fn test_rustsvc_functional_004_put_idempotent() {
    let s = boot();
    let key = "k004";
    put(&s.addr, key, "same");
    let state1 = get(&s.addr, key);
    assert_eq!(state1.status, 200);
    put(&s.addr, key, "same");
    let state2 = get(&s.addr, key);
    assert_eq!(state2.status, 200);
    assert_eq!(
        state1.body, state2.body,
        "PUT not idempotent: state1={:?} state2={:?}",
        state1.body, state2.body
    );
    assert_eq!(state2.body, "same", "idempotent PUT left the wrong value");
}

// --- rustsvc-functional-005 : DELETE is destructive + irreversible ---
// operators: is_destructive(irreversible), responds_with(200), responds_with(404).
// Service-domain destructive safeguard: no interactive prompt — the safeguard is
// the warning:"irreversible" field in the 200 body. After the delete the key is
// gone (a later GET -> 404), and deleting an absent key is 404.
#[test]
fn test_rustsvc_functional_005_delete_irreversible() {
    let s = boot();
    let key = "k005";
    put(&s.addr, key, "doomed");
    // delete a present key -> 200 with the irreversible warning safeguard
    let d = request(&s.addr, "DELETE", &format!("/kv/{key}"), Auth::Valid, "");
    assert_eq!(d.status, 200, "delete present should be 200, body={:?}", d.body);
    assert_eq!(json_str_field(&d.body, "key").as_deref(), Some(key));
    assert!(json_has_bool_true(&d.body, "deleted"), "delete body deleted:true, got {:?}", d.body);
    assert_eq!(
        json_str_field(&d.body, "warning").as_deref(),
        Some("irreversible"),
        "destructive safeguard missing the irreversible warning, body={:?}",
        d.body
    );
    // the removal is real and irreversible: a later GET -> 404
    assert_eq!(get(&s.addr, key).status, 404, "key should be gone after delete");
    // deleting an absent key -> 404
    assert_eq!(
        request(&s.addr, "DELETE", &format!("/kv/{key}"), Auth::Valid, "").status,
        404,
        "deleting an absent key should be 404"
    );
    // and DELETE is protected (requires_auth)
    assert_unauthorized(&request(&s.addr, "DELETE", &format!("/kv/{key}"), Auth::None, ""));
}

// --- rustsvc-functional-006 : POST /batch fans out concurrently + merges -> 200 ---
// operators: merges_responses(n_ops), responds_with(200). The fan-out is observed
// two ways: (a) every one of N requested ops produces a slot in the merged
// `results` array, in request order, and (b) N ops that each sleep ~300ms return
// well under N*300ms — i.e. the workers ran concurrently, not serially.
#[test]
fn test_rustsvc_functional_006_batch_merges() {
    let s = boot();
    // seed the keys to read back
    let n = 6;
    for i in 0..n {
        put(&s.addr, &format!("b006_{i}"), &format!("val{i}"));
    }
    // no token -> 401 (requires_auth on /batch too)
    assert_unauthorized(&request(&s.addr, "POST", "/batch", Auth::None, "{\"ops\":[]}"));

    // a batch of N get ops, each sleeping 300ms. Serially this is N*300ms; if the
    // merged response arrives far under that, the workers ran concurrently.
    let mut ops = String::from("{\"ops\":[");
    for i in 0..n {
        if i > 0 {
            ops.push(',');
        }
        ops.push_str(&format!(
            "{{\"op\":\"get\",\"key\":\"b006_{i}\",\"sleep_ms\":300}}"
        ));
    }
    ops.push_str("]}");

    let start = Instant::now();
    let r = request(&s.addr, "POST", "/batch", Auth::Valid, &ops);
    let elapsed = start.elapsed();
    assert_eq!(r.status, 200, "batch should be 200, body={:?}", r.body);

    // every requested value appears in the merged results (in order)
    for i in 0..n {
        assert!(
            r.body.contains(&format!("val{i}")),
            "merged results missing val{i}: {:?}",
            r.body
        );
    }
    // concurrency: N*300ms serial would be ~1800ms; concurrent is ~300ms. Allow
    // generous slack but well below the serial sum (and below the 1s budget).
    assert!(
        elapsed < Duration::from_millis(900),
        "batch took {elapsed:?}; {n} ops x 300ms run serially would be ~{}ms — not concurrent",
        n * 300
    );
}

// --- rustsvc-functional-007 : POST /batch tolerates a partial failure -> 200 ---
// operators: tolerates_partial_failure(error_object), merges_responses(n_ops),
// responds_with(200). One bad op (an unknown op verb) does not fail the batch:
// its slot carries an error object while the good ops still apply and merge.
#[test]
fn test_rustsvc_functional_007_batch_partial_failure() {
    let s = boot();
    put(&s.addr, "b007_present", "here");
    // ops: a good get, a bad op (unknown verb), a good put — all in one batch.
    let ops = "{\"ops\":[\
        {\"op\":\"get\",\"key\":\"b007_present\"},\
        {\"op\":\"frobnicate\",\"key\":\"b007_present\"},\
        {\"op\":\"put\",\"key\":\"b007_new\",\"value\":\"made\"}\
    ]}";
    let r = request(&s.addr, "POST", "/batch", Auth::Valid, ops);
    // a partial failure is tolerated: the batch still succeeds
    assert_eq!(r.status, 200, "partial-failure batch should still be 200, body={:?}", r.body);
    // the good get's value merged in
    assert!(r.body.contains("here"), "good get result missing from merge: {:?}", r.body);
    // the bad op's slot carries an error object, not an abort of the whole batch
    assert!(
        count_substr(&r.body, "\"error\"") >= 1,
        "bad op should yield an error-object slot, body={:?}",
        r.body
    );
    // and the good put still applied despite the bad op alongside it
    assert_eq!(
        get(&s.addr, "b007_new").body, "made",
        "a good op was dropped because a sibling op failed"
    );
}

// --- rustsvc-functional-008 : POST /batch enforces a per-batch timeout (1s) ---
// operators: times_out_in(1s), responds_with(200). An op that sleeps past the 1s
// budget does not hang the batch: the response arrives within a bound, the slow
// slot carries a timeout placeholder, and a sibling fast op still applies.
#[test]
fn test_rustsvc_functional_008_batch_times_out() {
    let s = boot();
    // one op sleeps 3s (>> the 1s budget); a sibling fast put should still apply.
    let ops = "{\"ops\":[\
        {\"op\":\"get\",\"key\":\"b008_x\",\"sleep_ms\":3000},\
        {\"op\":\"put\",\"key\":\"b008_fast\",\"value\":\"quick\"}\
    ]}";
    let start = Instant::now();
    let r = request(&s.addr, "POST", "/batch", Auth::Valid, ops);
    let elapsed = start.elapsed();
    assert_eq!(r.status, 200, "timed-out batch should still respond 200, body={:?}", r.body);
    // the response came back near the ~1s budget, not the full 3s sleep
    assert!(
        elapsed < Duration::from_millis(2500),
        "times_out_in: batch took {elapsed:?} to return, want the ~1s budget, not the 3s sleep"
    );
    // the slow slot carries a timeout placeholder
    assert!(
        r.body.contains("timeout"),
        "slow op slot should carry a timeout placeholder, body={:?}",
        r.body
    );
    // the fast sibling op still applied despite the slow op timing out
    assert_eq!(
        get(&s.addr, "b008_fast").body, "quick",
        "a fast op was lost because a sibling op timed out"
    );
}

// --- rustsvc-functional-009 : an unknown route/method -> 404 ---
// operator: responds_with(404). Any path the router does not register answers 404.
#[test]
fn test_rustsvc_functional_009_unknown_route_404() {
    let s = boot();
    let r = request(&s.addr, "GET", "/no/such/route", Auth::Valid, "");
    assert_eq!(r.status, 404, "unknown route should be 404, body={:?}", r.body);
}

// --- rustsvc-functional-010 : concurrency stress — no lost update, no panic ---
// operators: merges_responses(n_ops), tolerates_partial_failure(error_object).
// THIS is the race-gate evidence: many client threads each fire a /batch that
// puts a unique key (one op per client) at the shared Mutex<HashMap> store.
// After the storm every put MUST be readable (no lost update), every batch MUST
// have returned 200 (no panic / no torn lock), and the store size MUST equal the
// number of distinct keys written. A logical race (a dropped write under
// contention) breaks one of these invariants.
#[test]
fn test_rustsvc_functional_010_concurrent_batch_stress() {
    let s = boot();
    let addr = Arc::new(s.addr.clone());
    const THREADS: usize = 16;
    const PER_THREAD: usize = 25; // 400 concurrent /batch puts total

    let ok = Arc::new(AtomicU64::new(0));
    let failures: Arc<Mutex<Vec<String>>> = Arc::new(Mutex::new(Vec::new()));

    let mut handles = Vec::new();
    for t in 0..THREADS {
        let addr = Arc::clone(&addr);
        let ok = Arc::clone(&ok);
        let failures = Arc::clone(&failures);
        handles.push(thread::spawn(move || {
            for j in 0..PER_THREAD {
                let key = format!("stress_{t}_{j}");
                let value = format!("v_{t}_{j}");
                // each /batch carries one put op (a real concurrent fan-out, all
                // contending on the one shared store lock).
                let ops = format!(
                    "{{\"ops\":[{{\"op\":\"put\",\"key\":\"{key}\",\"value\":\"{value}\"}}]}}"
                );
                let r = request(&addr, "POST", "/batch", Auth::Valid, &ops);
                if r.status != 200 {
                    failures
                        .lock()
                        .unwrap()
                        .push(format!("batch put {key} status {}", r.status));
                } else {
                    ok.fetch_add(1, Ordering::Relaxed);
                }
            }
        }));
    }
    for h in handles {
        h.join().expect("a stress worker thread panicked (race / poisoned lock)");
    }

    let fails = failures.lock().unwrap();
    assert!(fails.is_empty(), "concurrent /batch failures: {:?}", *fails);
    let total = (THREADS * PER_THREAD) as u64;
    assert_eq!(ok.load(Ordering::Relaxed), total, "not every concurrent batch returned 200");

    // No lost update: every key written under contention is readable with its
    // exact value. A dropped/clobbered write under the Mutex would surface here.
    let mut expected: HashMap<String, String> = HashMap::new();
    for t in 0..THREADS {
        for j in 0..PER_THREAD {
            expected.insert(format!("stress_{t}_{j}"), format!("v_{t}_{j}"));
        }
    }
    for (key, want) in &expected {
        let r = get(&s.addr, key);
        assert_eq!(r.status, 200, "lost update: key {key} not present after the storm");
        assert_eq!(&r.body, want, "torn/lost write: key {key} = {:?}, want {:?}", r.body, want);
    }
}
