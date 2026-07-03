// rkv — a tiny persistent key/value store CLI.
//
// Store: a JSON file at $RKV_STORE (default: rkv.json in cwd).
// Commands: version | set <key> <value> | get <key> | del <key> | list | clear
// Exit codes: 0 success, 2 usage error, 4 not_found.
// JSON stream -> stdout; diagnostics -> stderr.
// Mutations are atomic: write temp file in the same dir, then rename.
// Zero third-party crates.

use std::collections::BTreeMap;
use std::env;
use std::fs;
use std::io::{self, BufRead, Write};
use std::path::{Path, PathBuf};
use std::process::exit;

const VERSION: &str = env!("CARGO_PKG_VERSION");

// ---------------------------------------------------------------------------
// Store I/O
// ---------------------------------------------------------------------------

/// Returns the store path from RKV_STORE env, defaulting to "rkv.json".
fn store_path() -> PathBuf {
    match env::var("RKV_STORE") {
        Ok(v) if !v.is_empty() => PathBuf::from(v),
        _ => PathBuf::from("rkv.json"),
    }
}

/// Loads the JSON object from disk. Returns an empty map if the file does not
/// exist. Panics on a corrupt file (this is a local dev tool; corruption is out
/// of scope without crash-injection).
fn load(path: &Path) -> BTreeMap<String, String> {
    let text = match fs::read_to_string(path) {
        Ok(t) => t,
        Err(ref e) if e.kind() == io::ErrorKind::NotFound => return BTreeMap::new(),
        Err(e) => {
            eprintln!("rkv: error reading store: {e}");
            exit(1);
        }
    };
    parse_json_object(&text).unwrap_or_else(|| {
        eprintln!("rkv: corrupt store file");
        exit(1);
    })
}

/// Writes the map to the store atomically (temp file + rename).
fn save(path: &Path, map: &BTreeMap<String, String>) {
    let dir = path.parent().unwrap_or_else(|| Path::new("."));
    // Create the temp file in the same directory so rename is atomic.
    let tmp = dir.join(format!(
        ".rkv-tmp-{}.json",
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_nanos()
    ));
    let json = serialize_json_object(map);
    if let Err(e) = fs::write(&tmp, &json) {
        eprintln!("rkv: error writing temp store: {e}");
        exit(1);
    }
    if let Err(e) = fs::rename(&tmp, path) {
        let _ = fs::remove_file(&tmp);
        eprintln!("rkv: error renaming temp store: {e}");
        exit(1);
    }
}

// ---------------------------------------------------------------------------
// Minimal JSON serialiser / parser (no external crates)
// ---------------------------------------------------------------------------

/// Serialises a BTreeMap<String, String> to a compact JSON object.
fn serialize_json_object(map: &BTreeMap<String, String>) -> String {
    let mut out = String::from("{");
    let mut first = true;
    for (k, v) in map {
        if !first {
            out.push(',');
        }
        first = false;
        out.push('"');
        json_escape(k, &mut out);
        out.push_str("\":\"");
        json_escape(v, &mut out);
        out.push('"');
    }
    out.push('}');
    out
}

fn json_escape(s: &str, out: &mut String) {
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 => {
                out.push_str(&format!("\\u{:04x}", c as u32));
            }
            c => out.push(c),
        }
    }
}

/// Parses a flat JSON object {"k":"v",...} -> BTreeMap. Returns None on syntax
/// error. Handles only string values (rkv never writes anything else).
fn parse_json_object(text: &str) -> Option<BTreeMap<String, String>> {
    let s = text.trim();
    let bytes = s.as_bytes();
    if bytes.first() != Some(&b'{') || bytes.last() != Some(&b'}') {
        return None;
    }
    let mut map = BTreeMap::new();
    let chars: Vec<char> = s[1..s.len() - 1].chars().collect();
    let n = chars.len();
    let mut i = 0usize;

    macro_rules! skip_ws {
        () => {
            while i < n && chars[i].is_whitespace() {
                i += 1;
            }
        };
    }

    macro_rules! read_string {
        () => {{
            if i >= n || chars[i] != '"' {
                return None;
            }
            i += 1;
            let mut out = String::new();
            loop {
                if i >= n {
                    return None;
                }
                let c = chars[i];
                i += 1;
                match c {
                    '"' => break out,
                    '\\' => {
                        if i >= n {
                            return None;
                        }
                        let e = chars[i];
                        i += 1;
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
                                if i + 4 > n {
                                    return None;
                                }
                                let hex: String = chars[i..i + 4].iter().collect();
                                i += 4;
                                let cp = u32::from_str_radix(&hex, 16).ok()?;
                                out.push(char::from_u32(cp)?);
                            }
                            _ => return None,
                        }
                    }
                    _ => out.push(c),
                }
            }
        }};
    }

    skip_ws!();
    if i >= n {
        return Some(map); // empty object
    }
    loop {
        skip_ws!();
        let key = read_string!();
        skip_ws!();
        if i >= n || chars[i] != ':' {
            return None;
        }
        i += 1;
        skip_ws!();
        let val = read_string!();
        map.insert(key, val);
        skip_ws!();
        if i >= n {
            break;
        }
        if chars[i] == ',' {
            i += 1;
            continue;
        }
        return None;
    }
    Some(map)
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

fn cmd_version() {
    println!("{{\"name\":\"rkv\",\"version\":\"{VERSION}\"}}");
}

fn cmd_set(path: &Path, key: &str, value: &str) {
    let mut map = load(path);
    map.insert(key.to_string(), value.to_string());
    save(path, &map);
}

fn cmd_get(path: &Path, key: &str) {
    let map = load(path);
    match map.get(key) {
        Some(v) => println!("{v}"),
        None => {
            eprintln!("rkv: key not found: {key}");
            exit(4);
        }
    }
}

fn cmd_del(path: &Path, key: &str) {
    let mut map = load(path);
    if !map.contains_key(key) {
        eprintln!("rkv: key not found: {key}");
        exit(4);
    }
    map.remove(key);
    save(path, &map);
}

fn cmd_list(path: &Path) {
    let map = load(path);
    println!("{}", serialize_json_object(&map));
}

fn cmd_clear(path: &Path) {
    eprint!("clear all pairs? [y/N] ");
    // flush so the prompt appears before we block on stdin
    let _ = io::stderr().flush();

    let stdin = io::stdin();
    let mut line = String::new();
    let _ = stdin.lock().read_line(&mut line);

    if line.trim() == "y" {
        save(path, &BTreeMap::new());
    }
    // Any other reply: leave the store unchanged and exit 0.
}

// ---------------------------------------------------------------------------
// Entry point
// ---------------------------------------------------------------------------

fn main() {
    let args: Vec<String> = env::args().collect();
    // args[0] is the binary name; args[1..] are the user's arguments.
    if args.len() < 2 {
        eprintln!("rkv: usage: rkv <command> [args...]");
        eprintln!("commands: version | set <key> <value> | get <key> | del <key> | list | clear");
        exit(2);
    }

    let path = store_path();

    match args[1].as_str() {
        "version" => cmd_version(),

        "set" => {
            if args.len() < 4 {
                eprintln!("rkv: usage: rkv set <key> <value>");
                exit(2);
            }
            cmd_set(&path, &args[2], &args[3]);
        }

        "get" => {
            if args.len() < 3 {
                eprintln!("rkv: usage: rkv get <key>");
                exit(2);
            }
            cmd_get(&path, &args[2]);
        }

        "del" => {
            if args.len() < 3 {
                eprintln!("rkv: usage: rkv del <key>");
                exit(2);
            }
            cmd_del(&path, &args[2]);
        }

        "list" => cmd_list(&path),

        "clear" => cmd_clear(&path),

        cmd => {
            eprintln!("rkv: unknown command: {cmd}");
            eprintln!("commands: version | set <key> <value> | get <key> | del <key> | list | clear");
            exit(2);
        }
    }
}
