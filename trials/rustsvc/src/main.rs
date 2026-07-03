// rkvd — a tiny HTTP key/value service.
// Hand-rolled HTTP/1.1 over std::net, zero third-party crates.
// Shared in-memory store: Mutex<HashMap<String, String>>.
// Auth: Bearer token from RKVD_TOKEN env var.
// Routes: GET/PUT/DELETE /kv/{key}, POST /batch.
// Readiness: prints "LISTENING 127.0.0.1:<port>" after binding.

use std::collections::HashMap;
use std::env;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

type Store = Arc<Mutex<HashMap<String, String>>>;

fn main() {
    let port: u16 = env::var("PORT")
        .ok()
        .and_then(|p| p.parse().ok())
        .unwrap_or(0);

    let token = env::var("RKVD_TOKEN").unwrap_or_default();
    if token.is_empty() {
        // Fail closed: the contract is that every request carries a bearer token,
        // so an unset/empty RKVD_TOKEN is a misconfiguration, not "auth disabled".
        eprintln!("rkvd: RKVD_TOKEN must be set (refusing to serve without a bearer token)");
        std::process::exit(2);
    }

    let listener = match TcpListener::bind(("127.0.0.1", port)) {
        Ok(l) => l,
        Err(e) => {
            eprintln!("bind failed: {e}");
            std::process::exit(1);
        }
    };
    let addr = listener.local_addr().expect("local_addr");
    // Strict readiness contract: exactly this line, first, after binding.
    println!("LISTENING {addr}");
    let _ = std::io::stdout().flush();

    let store: Store = Arc::new(Mutex::new(HashMap::new()));

    for stream in listener.incoming() {
        let stream = match stream {
            Ok(s) => s,
            Err(_) => continue,
        };
        let store = Arc::clone(&store);
        let token = token.clone();
        thread::spawn(move || {
            handle_connection(stream, store, &token);
        });
    }
}

// ---------------------------------------------------------------------------
// HTTP request parsing
// ---------------------------------------------------------------------------

struct Request {
    method: String,
    path: String,
    headers: HashMap<String, String>,
    body: Vec<u8>,
}

fn read_request(stream: &mut TcpStream) -> Option<Request> {
    stream
        .set_read_timeout(Some(Duration::from_secs(30)))
        .ok()?;

    let mut reader = BufReader::new(stream.try_clone().ok()?);

    // Read request line
    let mut request_line = String::new();
    reader.read_line(&mut request_line).ok()?;
    let request_line = request_line.trim();
    let mut parts = request_line.splitn(3, ' ');
    let method = parts.next()?.to_string();
    let path = parts.next()?.to_string();

    // Read headers
    let mut headers: HashMap<String, String> = HashMap::new();
    loop {
        let mut line = String::new();
        reader.read_line(&mut line).ok()?;
        let line = line.trim_end_matches(|c| c == '\r' || c == '\n');
        if line.is_empty() {
            break;
        }
        if let Some(colon) = line.find(':') {
            let name = line[..colon].trim().to_lowercase();
            let value = line[colon + 1..].trim().to_string();
            headers.insert(name, value);
        }
    }

    // Read body based on Content-Length
    let content_length: usize = headers
        .get("content-length")
        .and_then(|v| v.parse().ok())
        .unwrap_or(0);
    let mut body = vec![0u8; content_length];
    if content_length > 0 {
        reader.read_exact(&mut body).ok()?;
    }

    Some(Request {
        method,
        path,
        headers,
        body,
    })
}

// ---------------------------------------------------------------------------
// HTTP response writing
// ---------------------------------------------------------------------------

fn write_response(stream: &mut TcpStream, status: u16, reason: &str, body: &[u8], content_type: &str) {
    let header = format!(
        "HTTP/1.1 {status} {reason}\r\nContent-Type: {content_type}\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
        body.len()
    );
    let _ = stream.write_all(header.as_bytes());
    let _ = stream.write_all(body);
    let _ = stream.flush();
}

fn json_response(stream: &mut TcpStream, status: u16, reason: &str, body: &str) {
    write_response(stream, status, reason, body.as_bytes(), "application/json");
}

// ---------------------------------------------------------------------------
// Auth check
// ---------------------------------------------------------------------------

fn check_auth(headers: &HashMap<String, String>, token: &str) -> bool {
    if token.is_empty() {
        return false; // defense in depth: no token configured -> nothing authenticates
    }
    match headers.get("authorization") {
        None => false,
        Some(v) => {
            if let Some(bearer) = v.strip_prefix("Bearer ") {
                bearer == token
            } else {
                false
            }
        }
    }
}

// ---------------------------------------------------------------------------
// Connection handler
// ---------------------------------------------------------------------------

fn handle_connection(mut stream: TcpStream, store: Store, token: &str) {
    let req = match read_request(&mut stream) {
        Some(r) => r,
        None => return,
    };

    // Auth check for all routes
    if !check_auth(&req.headers, token) {
        json_response(
            &mut stream,
            401,
            "Unauthorized",
            "{\"error\":\"unauthorized\"}",
        );
        return;
    }

    // Route dispatch
    let path = req.path.as_str();
    let method = req.method.as_str();

    if path == "/batch" && method == "POST" {
        handle_batch(&mut stream, store, &req.body);
        return;
    }

    if let Some(key) = path.strip_prefix("/kv/") {
        if !key.is_empty() && !key.contains('/') {
            match method {
                "GET" => handle_get(&mut stream, store, key),
                "PUT" => handle_put(&mut stream, store, key, &req.body),
                "DELETE" => handle_delete(&mut stream, store, key),
                _ => json_response(&mut stream, 404, "Not Found", "{\"error\":\"not found\"}"),
            }
            return;
        }
    }

    // Unknown route
    json_response(&mut stream, 404, "Not Found", "{\"error\":\"not found\"}");
}

// ---------------------------------------------------------------------------
// Route handlers
// ---------------------------------------------------------------------------

fn handle_get(stream: &mut TcpStream, store: Store, key: &str) {
    let store = store.lock().unwrap();
    match store.get(key) {
        Some(value) => {
            write_response(stream, 200, "OK", value.as_bytes(), "text/plain");
        }
        None => {
            json_response(stream, 404, "Not Found", "{\"error\":\"not found\"}");
        }
    }
}

fn handle_put(stream: &mut TcpStream, store: Store, key: &str, body: &[u8]) {
    let value = String::from_utf8_lossy(body).to_string();
    let mut store = store.lock().unwrap();
    let created = !store.contains_key(key);
    store.insert(key.to_string(), value.clone());
    let status = if created { 201 } else { 200 };
    let reason = if created { "Created" } else { "OK" };
    // Escape key and value for JSON
    let key_json = json_escape(key);
    let value_json = json_escape(&value);
    let body = format!(
        "{{\"key\":\"{key_json}\",\"value\":\"{value_json}\",\"created\":{created}}}"
    );
    json_response(stream, status, reason, &body);
}

fn handle_delete(stream: &mut TcpStream, store: Store, key: &str) {
    let mut store = store.lock().unwrap();
    if store.remove(key).is_some() {
        let key_json = json_escape(key);
        let body = format!(
            "{{\"key\":\"{key_json}\",\"deleted\":true,\"warning\":\"irreversible\"}}"
        );
        json_response(stream, 200, "OK", &body);
    } else {
        json_response(stream, 404, "Not Found", "{\"error\":\"not found\"}");
    }
}

// ---------------------------------------------------------------------------
// /batch handler
// ---------------------------------------------------------------------------

// A batch op parsed from JSON
#[derive(Debug, Clone)]
struct BatchOp {
    op: String,
    key: String,
    value: Option<String>,
    sleep_ms: Option<u64>,
}

fn parse_batch_ops(body: &[u8]) -> Option<Vec<BatchOp>> {
    let text = std::str::from_utf8(body).ok()?;
    // Parse {"ops":[...]}
    // We need to find the "ops" array and parse each op object
    let ops_start = text.find("\"ops\"")?;
    let after_ops = &text[ops_start + 5..];
    let bracket_start = after_ops.find('[')?;
    let inner = &after_ops[bracket_start + 1..];

    let mut ops = Vec::new();
    let mut remaining = inner;

    loop {
        remaining = remaining.trim_start();
        if remaining.starts_with(']') {
            break;
        }
        if remaining.starts_with(',') {
            remaining = &remaining[1..];
            continue;
        }
        if !remaining.starts_with('{') {
            break;
        }
        // Find the matching closing brace for this object
        let (obj_str, rest) = extract_json_object(remaining)?;
        remaining = rest;

        let op = parse_string_field(obj_str, "op").unwrap_or_default();
        let key = parse_string_field(obj_str, "key").unwrap_or_default();
        let value = parse_string_field(obj_str, "value");
        let sleep_ms = parse_number_field(obj_str, "sleep_ms");

        ops.push(BatchOp {
            op,
            key,
            value,
            sleep_ms,
        });
    }

    Some(ops)
}

// Extract a JSON object string (from '{' to matching '}'), return (object_str, rest_of_input)
fn extract_json_object(s: &str) -> Option<(&str, &str)> {
    if !s.starts_with('{') {
        return None;
    }
    let mut depth = 0;
    let mut in_string = false;
    let mut escape = false;
    for (i, c) in s.char_indices() {
        if escape {
            escape = false;
            continue;
        }
        if in_string {
            if c == '\\' {
                escape = true;
            } else if c == '"' {
                in_string = false;
            }
            continue;
        }
        match c {
            '"' => in_string = true,
            '{' => depth += 1,
            '}' => {
                depth -= 1;
                if depth == 0 {
                    return Some((&s[..=i], &s[i + 1..]));
                }
            }
            _ => {}
        }
    }
    None
}

fn parse_string_field(obj: &str, key: &str) -> Option<String> {
    let needle = format!("\"{}\"", key);
    let k = obj.find(&needle)?;
    let after = &obj[k + needle.len()..];
    let colon = after.find(':')?;
    let rest = after[colon + 1..].trim_start();
    let rest = rest.strip_prefix('"')?;
    // Find closing quote, handling escapes
    let mut result = String::new();
    let mut chars = rest.chars();
    let mut escape = false;
    loop {
        match chars.next() {
            None => return None,
            Some('"') if !escape => break,
            Some('\\') if !escape => {
                escape = true;
            }
            Some(c) => {
                if escape {
                    match c {
                        'n' => result.push('\n'),
                        'r' => result.push('\r'),
                        't' => result.push('\t'),
                        '"' => result.push('"'),
                        '\\' => result.push('\\'),
                        _ => {
                            result.push('\\');
                            result.push(c);
                        }
                    }
                    escape = false;
                } else {
                    result.push(c);
                }
            }
        }
    }
    Some(result)
}

fn parse_number_field(obj: &str, key: &str) -> Option<u64> {
    let needle = format!("\"{}\"", key);
    let k = obj.find(&needle)?;
    let after = &obj[k + needle.len()..];
    let colon = after.find(':')?;
    let rest = after[colon + 1..].trim_start();
    let end = rest.find(|c: char| !c.is_ascii_digit()).unwrap_or(rest.len());
    rest[..end].parse().ok()
}

fn json_escape(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c => out.push(c),
        }
    }
    out
}

fn handle_batch(stream: &mut TcpStream, store: Store, body: &[u8]) {
    let ops = match parse_batch_ops(body) {
        Some(ops) => ops,
        None => {
            json_response(stream, 400, "Bad Request", "{\"error\":\"invalid batch body\"}");
            return;
        }
    };

    let n = ops.len();
    // Shared results vector, indexed by op position
    let results: Arc<Mutex<Vec<Option<String>>>> = Arc::new(Mutex::new(vec![None; n]));
    let deadline = Instant::now() + Duration::from_secs(1);

    let mut handles = Vec::new();
    for (i, op) in ops.into_iter().enumerate() {
        let store = Arc::clone(&store);
        let results = Arc::clone(&results);
        let handle = thread::spawn(move || {
            // Optional sleep (test/load hook)
            if let Some(ms) = op.sleep_ms {
                // Check if we still have budget before sleeping
                let remaining = deadline.saturating_duration_since(Instant::now());
                let sleep_dur = Duration::from_millis(ms).min(remaining);
                if sleep_dur.is_zero() {
                    let mut r = results.lock().unwrap();
                    r[i] = Some("{\"error\":\"timeout\"}".to_string());
                    return;
                }
                thread::sleep(sleep_dur);
            }

            // Check deadline before applying
            if Instant::now() > deadline {
                let mut r = results.lock().unwrap();
                r[i] = Some("{\"error\":\"timeout\"}".to_string());
                return;
            }

            let result = apply_batch_op(&op.op, &op.key, op.value.as_deref(), &store);
            let mut r = results.lock().unwrap();
            r[i] = Some(result);
        });
        handles.push(handle);
    }

    // Join every worker. We don't need a timed join: each worker is itself
    // deadline-aware (it clamps its own work to the per-batch budget), so join
    // returns promptly and the deadline is enforced inside the workers.
    let _ = deadline; // the deadline is consulted inside each worker, not here
    for handle in handles {
        let _ = handle.join();
    }

    // Fill in any slots that are still None with timeout placeholders
    // (shouldn't happen since threads are deadline-aware, but safety net)
    {
        let mut r = results.lock().unwrap();
        for slot in r.iter_mut() {
            if slot.is_none() {
                *slot = Some("{\"error\":\"timeout\"}".to_string());
            }
        }
    }

    let r = results.lock().unwrap();
    let mut body = String::from("{\"results\":[");
    for (i, slot) in r.iter().enumerate() {
        if i > 0 {
            body.push(',');
        }
        body.push_str(slot.as_deref().unwrap_or("{\"error\":\"timeout\"}"));
    }
    body.push_str("]}");
    drop(r);

    json_response(stream, 200, "OK", &body);
}

fn apply_batch_op(op: &str, key: &str, value: Option<&str>, store: &Store) -> String {
    match op {
        "get" => {
            let store = store.lock().unwrap();
            match store.get(key) {
                Some(v) => {
                    let v_json = json_escape(v);
                    format!("{{\"key\":\"{}\",\"value\":\"{v_json}\"}}", json_escape(key))
                }
                None => format!("{{\"key\":\"{}\",\"error\":\"not found\"}}", json_escape(key)),
            }
        }
        "put" => {
            let value = value.unwrap_or("");
            let mut store = store.lock().unwrap();
            let created = !store.contains_key(key);
            store.insert(key.to_string(), value.to_string());
            let status = if created { 201u16 } else { 200u16 };
            let key_json = json_escape(key);
            let val_json = json_escape(value);
            format!(
                "{{\"key\":\"{key_json}\",\"value\":\"{val_json}\",\"created\":{created},\"status\":{status}}}"
            )
        }
        "delete" => {
            let mut store = store.lock().unwrap();
            if store.remove(key).is_some() {
                let key_json = json_escape(key);
                format!("{{\"key\":\"{key_json}\",\"deleted\":true,\"warning\":\"irreversible\"}}")
            } else {
                let key_json = json_escape(key);
                format!("{{\"key\":\"{key_json}\",\"error\":\"not found\"}}")
            }
        }
        _ => {
            format!("{{\"error\":\"unknown op: {}\"}}", json_escape(op))
        }
    }
}
