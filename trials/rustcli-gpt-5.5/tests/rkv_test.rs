// Frozen integration oracle for rkv (cli-tool domain). Each test execs the real
// built binary via env!("CARGO_BIN_EXE_rkv") with an isolated RKV_STORE, driving
// it over argv / stdin / stdout / stderr / exit code. The reviewed copy IS the
// run copy (Cargo's tests/ integration tree). Do not edit except via the ratchet
// or the audited defect valve.
//
// Conventions (rust stack adapter):
//  - intent tests are named test_<mangled_intent_id>_<slug> (dashes -> underscores);
//    the intent id is the load-bearing part.
//  - helpers must NOT start with `test` (the completeness check counts every
//    `fn test...` as an intent test).
//  - zero third-party crates: JSON is parsed with a tiny hand-rolled reader that
//    only understands the flat {"k":"v",...} object rkv emits.

use std::collections::BTreeMap;
use std::io::Write;
use std::path::PathBuf;
use std::process::{Command, Stdio};

// --- helpers (NOT named test*) -------------------------------------------------

/// Outcome of one binary invocation: stdout, stderr, exit code.
struct Out {
    stdout: String,
    stderr: String,
    code: i32,
}

/// store_path returns a unique, isolated JSON store path per call. Using a fresh
/// temp dir per test keeps invocations from colliding (each test owns its store).
fn store_path(tag: &str) -> PathBuf {
    let mut p = std::env::temp_dir();
    let nanos = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_nanos();
    p.push(format!("rkv-test-{}-{}-{}", tag, std::process::id(), nanos));
    std::fs::create_dir_all(&p).unwrap();
    p.push("rkv.json");
    p
}

/// run_in execs the binary with RKV_STORE=store, feeding `stdin`, returning
/// captured stdout/stderr and the exit code.
fn run_in(store: &PathBuf, stdin: &str, args: &[&str]) -> Out {
    let mut child = Command::new(env!("CARGO_BIN_EXE_rkv"))
        .args(args)
        .env("RKV_STORE", store)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("failed to spawn rkv binary");
    child
        .stdin
        .as_mut()
        .unwrap()
        .write_all(stdin.as_bytes())
        .unwrap();
    let output = child.wait_with_output().expect("failed to wait on rkv");
    Out {
        stdout: String::from_utf8_lossy(&output.stdout).into_owned(),
        stderr: String::from_utf8_lossy(&output.stderr).into_owned(),
        code: output.status.code().unwrap_or(-1),
    }
}

/// parse_flat_object parses the flat string->string JSON object rkv emits for
/// `list` (and the object shape of `version`, whose values are strings). It is
/// deliberately minimal: it does not handle nested objects, arrays, or non-string
/// values — rkv never emits those on the surfaces under test. Returns None if the
/// text is not a well-formed flat object.
fn parse_flat_object(text: &str) -> Option<BTreeMap<String, String>> {
    let s = text.trim();
    let bytes = s.as_bytes();
    if bytes.first() != Some(&b'{') || bytes.last() != Some(&b'}') {
        return None;
    }
    let mut map = BTreeMap::new();
    let inner: Vec<char> = s[1..s.len() - 1].chars().collect();
    let mut i = 0usize;
    let n = inner.len();
    let skip_ws = |i: &mut usize, inner: &Vec<char>| {
        while *i < inner.len() && inner[*i].is_whitespace() {
            *i += 1;
        }
    };
    // a string literal starting at inner[i] == '"'; returns (decoded, next_index)
    let read_string = |i: &mut usize, inner: &Vec<char>| -> Option<String> {
        if *i >= inner.len() || inner[*i] != '"' {
            return None;
        }
        *i += 1;
        let mut out = String::new();
        while *i < inner.len() {
            let c = inner[*i];
            *i += 1;
            match c {
                '"' => return Some(out),
                '\\' => {
                    if *i >= inner.len() {
                        return None;
                    }
                    let e = inner[*i];
                    *i += 1;
                    match e {
                        '"' => out.push('"'),
                        '\\' => out.push('\\'),
                        '/' => out.push('/'),
                        'n' => out.push('\n'),
                        't' => out.push('\t'),
                        'r' => out.push('\r'),
                        'b' => out.push('\u{0008}'),
                        'f' => out.push('\u{000C}'),
                        'u' => {
                            if *i + 4 > inner.len() {
                                return None;
                            }
                            let hex: String = inner[*i..*i + 4].iter().collect();
                            *i += 4;
                            let cp = u32::from_str_radix(&hex, 16).ok()?;
                            out.push(char::from_u32(cp)?);
                        }
                        _ => return None,
                    }
                }
                _ => out.push(c),
            }
        }
        None
    };
    skip_ws(&mut i, &inner);
    if i >= n {
        return Some(map); // empty object {}
    }
    loop {
        skip_ws(&mut i, &inner);
        let key = read_string(&mut i, &inner)?;
        skip_ws(&mut i, &inner);
        if i >= n || inner[i] != ':' {
            return None;
        }
        i += 1;
        skip_ws(&mut i, &inner);
        let val = read_string(&mut i, &inner)?;
        map.insert(key, val);
        skip_ws(&mut i, &inner);
        if i >= n {
            break;
        }
        if inner[i] == ',' {
            i += 1;
            continue;
        }
        return None;
    }
    Some(map)
}

/// set_kv stores key=value with a valid invocation and asserts exit 0; the shared
/// write primitive several tests build on.
fn set_kv(store: &PathBuf, key: &str, value: &str) {
    let r = run_in(store, "", &["set", key, value]);
    assert_eq!(r.code, 0, "set {key} exit={} stderr={}", r.code, r.stderr);
}

// --- rustcli-functional-001 : version -> JSON object on stdout, exit 0 ---------
// operators: produces(json), writes_to(stdout), exits_with(0).
#[test]
fn test_rustcli_functional_001_version_json_stdout() {
    let store = store_path("f001");
    let r = run_in(&store, "", &["version"]);
    assert_eq!(r.code, 0, "version exit={} stderr={}", r.code, r.stderr);
    let obj = parse_flat_object(&r.stdout)
        .unwrap_or_else(|| panic!("version not a JSON object on stdout: {:?}", r.stdout));
    assert_eq!(
        obj.get("name").map(String::as_str),
        Some("rkv"),
        "version name = {:?}, want rkv (stdout={:?})",
        obj.get("name"),
        r.stdout
    );
    assert!(
        obj.contains_key("version"),
        "version object missing `version` key: {:?}",
        r.stdout
    );
}

// --- rustcli-functional-002 : set stores the pair, exit 0 ----------------------
// operators: writes_to(stdout), exits_with(0). The store really persisted: a
// later `get` returns the value.
#[test]
fn test_rustcli_functional_002_set_stores_pair() {
    let store = store_path("f002");
    let r = run_in(&store, "", &["set", "color", "blue"]);
    assert_eq!(r.code, 0, "set exit={} stderr={}", r.code, r.stderr);
    // and the value is actually retrievable
    let g = run_in(&store, "", &["get", "color"]);
    assert_eq!(g.code, 0, "get exit={} stderr={}", g.code, g.stderr);
    assert_eq!(
        g.stdout.trim(),
        "blue",
        "stored value not retrievable: {:?}",
        g.stdout
    );
}

// --- rustcli-functional-003 : set with missing args -> usage error (2, stderr) -
// operators: exits_with(2), writes_to(stderr).
#[test]
fn test_rustcli_functional_003_set_missing_args_exit2() {
    let store = store_path("f003");
    // missing value
    let r = run_in(&store, "", &["set", "lonelykey"]);
    assert_eq!(r.code, 2, "set <key> (no value) exit={}, want 2", r.code);
    assert!(
        !r.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
    // missing key and value entirely
    let r2 = run_in(&store, "", &["set"]);
    assert_eq!(r2.code, 2, "bare set exit={}, want 2", r2.code);
    assert!(
        !r2.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
}

// --- rustcli-functional-004 : set is idempotent (same value) -------------------
// operator: is_idempotent — setting a key to the value it already holds leaves
// identical observable state (the `list` output) and still exits 0.
#[test]
fn test_rustcli_functional_004_set_idempotent() {
    let store = store_path("f004");
    let r1 = run_in(&store, "", &["set", "k", "v"]);
    assert_eq!(r1.code, 0, "first set exit={}", r1.code);
    let state1 = run_in(&store, "", &["list"]);
    assert_eq!(state1.code, 0, "list exit={}", state1.code);

    let r2 = run_in(&store, "", &["set", "k", "v"]);
    assert_eq!(r2.code, 0, "second set exit={}, want 0 (idempotent)", r2.code);
    let state2 = run_in(&store, "", &["list"]);
    assert_eq!(state2.code, 0, "list exit={}", state2.code);

    assert_eq!(
        parse_flat_object(&state1.stdout),
        parse_flat_object(&state2.stdout),
        "set not idempotent: state after run 1 = {:?}, after run 2 = {:?}",
        state1.stdout,
        state2.stdout
    );
    let obj = parse_flat_object(&state2.stdout).expect("list not a JSON object");
    assert_eq!(
        obj.get("k").map(String::as_str),
        Some("v"),
        "idempotent set left wrong value: {:?}",
        state2.stdout
    );
}

// --- rustcli-functional-005 : get prints the value on stdout, exit 0 -----------
// operators: writes_to(stdout), exits_with(0).
#[test]
fn test_rustcli_functional_005_get_prints_value() {
    let store = store_path("f005");
    set_kv(&store, "greeting", "hello world");
    let r = run_in(&store, "", &["get", "greeting"]);
    assert_eq!(r.code, 0, "get exit={} stderr={}", r.code, r.stderr);
    assert_eq!(
        r.stdout.trim(),
        "hello world",
        "get value = {:?}, want \"hello world\"",
        r.stdout
    );
}

// --- rustcli-functional-006 : get on a missing key -> not_found (4, stderr) ----
// operators: exits_with(4), writes_to(stderr).
#[test]
fn test_rustcli_functional_006_get_missing_exit4() {
    let store = store_path("f006");
    let r = run_in(&store, "", &["get", "nope"]);
    assert_eq!(r.code, 4, "get missing exit={}, want 4", r.code);
    assert!(
        !r.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
}

// --- rustcli-functional-007 : del removes the key, exit 0 ----------------------
// operators: exits_with(0). After del the key is gone (a later get -> not_found).
#[test]
fn test_rustcli_functional_007_del_removes_key() {
    let store = store_path("f007");
    set_kv(&store, "doomed", "x");
    let r = run_in(&store, "", &["del", "doomed"]);
    assert_eq!(r.code, 0, "del exit={} stderr={}", r.code, r.stderr);
    // the removal is real: a later get -> not_found (exit 4)
    let g = run_in(&store, "", &["get", "doomed"]);
    assert_eq!(g.code, 4, "key still present after del: get exit={}", g.code);
}

// --- rustcli-functional-008 : del on a missing key -> not_found (4, stderr) ----
// operators: exits_with(4), writes_to(stderr).
#[test]
fn test_rustcli_functional_008_del_missing_exit4() {
    let store = store_path("f008");
    let r = run_in(&store, "", &["del", "ghost"]);
    assert_eq!(r.code, 4, "del missing exit={}, want 4", r.code);
    assert!(
        !r.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
}

// --- rustcli-functional-009 : list -> JSON object; empty store -> {} -----------
// operators: produces(json), writes_to(stdout), exits_with(0).
#[test]
fn test_rustcli_functional_009_list_json_object() {
    let store = store_path("f009");
    // empty store -> {}
    let empty = run_in(&store, "", &["list"]);
    assert_eq!(empty.code, 0, "list exit={}", empty.code);
    assert_eq!(
        empty.stdout.trim(),
        "{}",
        "empty store list = {:?}, want {{}}",
        empty.stdout.trim()
    );
    // populated store -> object with every pair
    set_kv(&store, "a", "1");
    set_kv(&store, "b", "2");
    let r = run_in(&store, "", &["list"]);
    assert_eq!(r.code, 0, "list exit={}", r.code);
    let obj = parse_flat_object(&r.stdout)
        .unwrap_or_else(|| panic!("list not a JSON object: {:?}", r.stdout));
    assert_eq!(obj.len(), 2, "list has {} pairs, want 2", obj.len());
    assert_eq!(obj.get("a").map(String::as_str), Some("1"));
    assert_eq!(obj.get("b").map(String::as_str), Some("2"));
}

// --- rustcli-functional-010 : clear is destructive; prompts; clears on `y` -----
// operators: is_destructive(irreversible), blocks_on(stdin), exits_with(0). The
// prompt is on stderr; the store is wiped only on a `y` line from stdin.
#[test]
fn test_rustcli_functional_010_clear_consent_yes_wipes() {
    let store = store_path("f010");
    set_kv(&store, "a", "1");
    set_kv(&store, "b", "2");
    let r = run_in(&store, "y\n", &["clear"]);
    assert_eq!(r.code, 0, "clear exit={} stderr={}", r.code, r.stderr);
    assert!(
        !r.stderr.trim().is_empty(),
        "expected a confirmation prompt on stderr, got {:?}",
        r.stderr
    );
    // the store is now empty
    let l = run_in(&store, "", &["list"]);
    assert_eq!(l.code, 0, "list exit={}", l.code);
    assert_eq!(
        l.stdout.trim(),
        "{}",
        "store not wiped after confirmed clear: {:?}",
        l.stdout
    );
}

// --- rustcli-functional-011 : clear with a non-`y` reply leaves store unchanged -
// operators: blocks_on(stdin), exits_with(0).
#[test]
fn test_rustcli_functional_011_clear_consent_no_keeps() {
    let store = store_path("f011");
    set_kv(&store, "keep", "me");
    let before = run_in(&store, "", &["list"]);
    let r = run_in(&store, "n\n", &["clear"]);
    assert_eq!(r.code, 0, "clear(n) exit={}, want 0", r.code);
    let after = run_in(&store, "", &["list"]);
    assert_eq!(after.code, 0, "list exit={}", after.code);
    assert_eq!(
        parse_flat_object(&before.stdout),
        parse_flat_object(&after.stdout),
        "store changed despite a non-confirming reply: before={:?} after={:?}",
        before.stdout,
        after.stdout
    );
    let obj = parse_flat_object(&after.stdout).expect("list not a JSON object");
    assert_eq!(
        obj.get("keep").map(String::as_str),
        Some("me"),
        "pair lost despite a non-confirming reply: {:?}",
        after.stdout
    );
}

// --- rustcli-functional-012 : an unknown command -> usage error (2, stderr) ----
// operators: exits_with(2), writes_to(stderr).
#[test]
fn test_rustcli_functional_012_unknown_command_exit2() {
    let store = store_path("f012");
    let r = run_in(&store, "", &["frobnicate"]);
    assert_eq!(r.code, 2, "unknown command exit={}, want 2", r.code);
    assert!(
        !r.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
    // a bare invocation with no command is also a usage error
    let bare = run_in(&store, "", &[]);
    assert_eq!(bare.code, 2, "bare invocation exit={}, want 2", bare.code);
    assert!(
        !bare.stderr.trim().is_empty(),
        "expected a diagnostic on stderr"
    );
}
