use std::collections::HashMap;
use std::env;
use std::fmt::Write as _;
use std::io::{Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::{mpsc, Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

type Store = Arc<Mutex<HashMap<String, String>>>;

struct Request {
    method: String,
    path: String,
    headers: Vec<(String, String)>,
    body: Vec<u8>,
}

#[derive(Clone)]
struct BatchOp {
    op: Option<String>,
    key: Option<String>,
    value: Option<String>,
    sleep_ms: u64,
}

fn main() -> std::io::Result<()> {
    let port = env::var("PORT")
        .ok()
        .and_then(|value| value.parse::<u16>().ok())
        .unwrap_or(0);
    let token = Arc::new(env::var("RKVD_TOKEN").unwrap_or_default());
    let store: Store = Arc::new(Mutex::new(HashMap::new()));
    let listener = TcpListener::bind(("127.0.0.1", port))?;
    let addr = listener.local_addr()?;

    println!("LISTENING {}", addr);
    std::io::stdout().flush()?;

    for stream in listener.incoming() {
        match stream {
            Ok(stream) => {
                let token = Arc::clone(&token);
                let store = Arc::clone(&store);
                thread::spawn(move || {
                    handle_connection(stream, token, store);
                });
            }
            Err(_) => continue,
        }
    }

    Ok(())
}

fn handle_connection(mut stream: TcpStream, token: Arc<String>, store: Store) {
    let request = match read_request(&mut stream) {
        Some(request) => request,
        None => {
            let _ = write_json(&mut stream, 404, r#"{"error":"not_found"}"#);
            return;
        }
    };

    if !authorized(&request, &token) {
        let _ = write_json(&mut stream, 401, r#"{"error":"unauthorized"}"#);
        return;
    }

    let route_path = request.path.split('?').next().unwrap_or(&request.path);
    if request.method == "GET" && route_path.starts_with("/kv/") && route_path.len() > 4 {
        let key = &route_path[4..];
        let value = store.lock().ok().and_then(|guard| guard.get(key).cloned());
        match value {
            Some(value) => {
                let _ = write_response(&mut stream, 200, "text/plain", value.as_bytes());
            }
            None => {
                let _ = write_json(&mut stream, 404, r#"{"error":"not_found"}"#);
            }
        }
        return;
    }

    if request.method == "PUT" && route_path.starts_with("/kv/") && route_path.len() > 4 {
        let key = route_path[4..].to_string();
        let value = String::from_utf8(request.body)
            .unwrap_or_else(|err| String::from_utf8_lossy(err.as_bytes()).into_owned());
        let created = {
            let mut guard = match store.lock() {
                Ok(guard) => guard,
                Err(_) => {
                    let _ = write_json(&mut stream, 404, r#"{"error":"store_unavailable"}"#);
                    return;
                }
            };
            guard.insert(key.clone(), value.clone()).is_none()
        };
        let body = put_result(&key, &value, created);
        let _ = write_json(&mut stream, if created { 201 } else { 200 }, &body);
        return;
    }

    if request.method == "DELETE" && route_path.starts_with("/kv/") && route_path.len() > 4 {
        let key = route_path[4..].to_string();
        let deleted = {
            let mut guard = match store.lock() {
                Ok(guard) => guard,
                Err(_) => {
                    let _ = write_json(&mut stream, 404, r#"{"error":"store_unavailable"}"#);
                    return;
                }
            };
            guard.remove(&key).is_some()
        };
        if deleted {
            let body = delete_result(&key);
            let _ = write_json(&mut stream, 200, &body);
        } else {
            let _ = write_json(&mut stream, 404, r#"{"error":"not_found"}"#);
        }
        return;
    }

    if request.method == "POST" && route_path == "/batch" {
        let body = String::from_utf8(request.body)
            .unwrap_or_else(|err| String::from_utf8_lossy(err.as_bytes()).into_owned());
        match parse_batch_ops(&body) {
            Ok(ops) => {
                let response = run_batch(ops, store);
                let _ = write_json(&mut stream, 200, &response);
            }
            Err(error) => {
                let response = format!(r#"{{"error":{}}}"#, json_string(&error));
                let _ = write_json(&mut stream, 200, &response);
            }
        }
        return;
    }

    let _ = write_json(&mut stream, 404, r#"{"error":"not_found"}"#);
}

fn read_request(stream: &mut TcpStream) -> Option<Request> {
    let _ = stream.set_read_timeout(Some(Duration::from_secs(5)));
    let mut data = Vec::new();
    let mut buf = [0u8; 1024];
    let header_end = loop {
        let read = stream.read(&mut buf).ok()?;
        if read == 0 {
            return None;
        }
        data.extend_from_slice(&buf[..read]);
        if let Some(pos) = find_header_end(&data) {
            break pos;
        }
        if data.len() > 1024 * 1024 {
            return None;
        }
    };

    let header_text = String::from_utf8_lossy(&data[..header_end]).into_owned();
    let mut lines = header_text.lines();
    let request_line = lines.next()?;
    let mut parts = request_line.split_whitespace();
    let method = parts.next()?.to_string();
    let path = parts.next()?.to_string();
    let mut headers = Vec::new();
    let mut content_length = 0usize;

    for line in lines {
        if let Some((name, value)) = line.split_once(':') {
            let name = name.trim().to_string();
            let value = value.trim().to_string();
            if name.eq_ignore_ascii_case("Content-Length") {
                content_length = value.parse::<usize>().ok()?;
            }
            headers.push((name, value));
        }
    }

    let body_start = header_end
        + if data.get(header_end..header_end + 4) == Some(b"\r\n\r\n") {
            4
        } else {
            2
        };
    let mut body = data.get(body_start..).unwrap_or(&[]).to_vec();
    while body.len() < content_length {
        let read = stream.read(&mut buf).ok()?;
        if read == 0 {
            return None;
        }
        body.extend_from_slice(&buf[..read]);
    }
    body.truncate(content_length);

    Some(Request {
        method,
        path,
        headers,
        body,
    })
}

fn find_header_end(data: &[u8]) -> Option<usize> {
    data.windows(4)
        .position(|window| window == b"\r\n\r\n")
        .or_else(|| data.windows(2).position(|window| window == b"\n\n"))
}

fn authorized(request: &Request, token: &str) -> bool {
    request.headers.iter().any(|(name, value)| {
        name.eq_ignore_ascii_case("Authorization")
            && value
                .strip_prefix("Bearer ")
                .map(|candidate| candidate == token)
                .unwrap_or(false)
    })
}

fn write_json(stream: &mut TcpStream, status: u16, body: &str) -> std::io::Result<()> {
    write_response(stream, status, "application/json", body.as_bytes())
}

fn write_response(
    stream: &mut TcpStream,
    status: u16,
    content_type: &str,
    body: &[u8],
) -> std::io::Result<()> {
    let reason = match status {
        200 => "OK",
        201 => "Created",
        401 => "Unauthorized",
        404 => "Not Found",
        _ => "OK",
    };
    write!(
        stream,
        "HTTP/1.1 {} {}\r\nContent-Length: {}\r\nContent-Type: {}\r\nConnection: close\r\n\r\n",
        status,
        reason,
        body.len(),
        content_type
    )?;
    stream.write_all(body)?;
    stream.flush()
}

fn run_batch(ops: Vec<BatchOp>, store: Store) -> String {
    let len = ops.len();
    let (tx, rx) = mpsc::channel();
    let deadline = Instant::now() + Duration::from_secs(1);

    for (index, op) in ops.into_iter().enumerate() {
        let tx = tx.clone();
        let store = Arc::clone(&store);
        thread::spawn(move || {
            if op.sleep_ms > 0 {
                thread::sleep(Duration::from_millis(op.sleep_ms));
            }
            if Instant::now() >= deadline {
                let _ = tx.send((index, r#"{"error":"timeout"}"#.to_string()));
                return;
            }
            let result = apply_batch_op(op, store);
            let _ = tx.send((index, result));
        });
    }
    drop(tx);

    let mut results: Vec<Option<String>> = vec![None; len];
    let mut received = 0usize;
    while received < len {
        let now = Instant::now();
        if now >= deadline {
            break;
        }
        match rx.recv_timeout(deadline.saturating_duration_since(now)) {
            Ok((index, result)) => {
                if index < len && results[index].is_none() {
                    results[index] = Some(result);
                    received += 1;
                }
            }
            Err(mpsc::RecvTimeoutError::Timeout) => break,
            Err(mpsc::RecvTimeoutError::Disconnected) => break,
        }
    }

    let mut body = String::from(r#"{"results":["#);
    for (index, result) in results.into_iter().enumerate() {
        if index > 0 {
            body.push(',');
        }
        body.push_str(&result.unwrap_or_else(|| r#"{"error":"timeout"}"#.to_string()));
    }
    body.push_str("]}");
    body
}

fn apply_batch_op(op: BatchOp, store: Store) -> String {
    let op_name = match op.op {
        Some(op_name) => op_name,
        None => return error_result("missing_op"),
    };
    let key = match op.key {
        Some(key) if !key.is_empty() => key,
        _ => return error_result("missing_key"),
    };

    match op_name.as_str() {
        "get" => {
            let value = store.lock().ok().and_then(|guard| guard.get(&key).cloned());
            match value {
                Some(value) => {
                    format!(
                        r#"{{"key":{},"value":{}}}"#,
                        json_string(&key),
                        json_string(&value)
                    )
                }
                None => error_result("not_found"),
            }
        }
        "put" => {
            let value = match op.value {
                Some(value) => value,
                None => return error_result("missing_value"),
            };
            let created = match store.lock() {
                Ok(mut guard) => guard.insert(key.clone(), value.clone()).is_none(),
                Err(_) => return error_result("store_unavailable"),
            };
            put_result(&key, &value, created)
        }
        "delete" => {
            let deleted = match store.lock() {
                Ok(mut guard) => guard.remove(&key).is_some(),
                Err(_) => return error_result("store_unavailable"),
            };
            if deleted {
                delete_result(&key)
            } else {
                error_result("not_found")
            }
        }
        _ => error_result("unknown_op"),
    }
}

fn put_result(key: &str, value: &str, created: bool) -> String {
    format!(
        r#"{{"key":{},"value":{},"created":{}}}"#,
        json_string(key),
        json_string(value),
        created
    )
}

fn delete_result(key: &str) -> String {
    format!(
        r#"{{"key":{},"deleted":true,"warning":"irreversible"}}"#,
        json_string(key)
    )
}

fn error_result(error: &str) -> String {
    format!(r#"{{"error":{}}}"#, json_string(error))
}

fn json_string(value: &str) -> String {
    let mut out = String::from("\"");
    for ch in value.chars() {
        match ch {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            '\u{08}' => out.push_str("\\b"),
            '\u{0c}' => out.push_str("\\f"),
            ch if ch < ' ' => {
                let _ = write!(out, "\\u{:04x}", ch as u32);
            }
            ch => out.push(ch),
        }
    }
    out.push('"');
    out
}

fn parse_batch_ops(input: &str) -> Result<Vec<BatchOp>, String> {
    let mut parser = JsonParser::new(input);
    let json = parser.parse()?;
    let object = match json {
        JsonValue::Object(object) => object,
        _ => return Err("invalid_batch".to_string()),
    };
    let ops = match object_get(&object, "ops") {
        Some(JsonValue::Array(ops)) => ops,
        _ => return Err("missing_ops".to_string()),
    };

    let mut parsed = Vec::with_capacity(ops.len());
    for op in ops {
        match op {
            JsonValue::Object(fields) => parsed.push(BatchOp {
                op: object_get(fields, "op").and_then(json_as_string),
                key: object_get(fields, "key").and_then(json_as_string),
                value: object_get(fields, "value").and_then(json_as_string),
                sleep_ms: object_get(fields, "sleep_ms")
                    .and_then(json_as_u64)
                    .unwrap_or(0),
            }),
            _ => parsed.push(BatchOp {
                op: None,
                key: None,
                value: None,
                sleep_ms: 0,
            }),
        }
    }
    Ok(parsed)
}

fn object_get<'a>(object: &'a [(String, JsonValue)], key: &str) -> Option<&'a JsonValue> {
    object
        .iter()
        .find_map(|(name, value)| if name == key { Some(value) } else { None })
}

fn json_as_string(value: &JsonValue) -> Option<String> {
    match value {
        JsonValue::String(value) => Some(value.clone()),
        _ => None,
    }
}

fn json_as_u64(value: &JsonValue) -> Option<u64> {
    match value {
        JsonValue::Number(value) => (*value).try_into().ok(),
        _ => None,
    }
}

#[derive(Debug)]
enum JsonValue {
    Null,
    Bool,
    Number(i64),
    String(String),
    Array(Vec<JsonValue>),
    Object(Vec<(String, JsonValue)>),
}

struct JsonParser<'a> {
    input: &'a str,
    pos: usize,
}

impl<'a> JsonParser<'a> {
    fn new(input: &'a str) -> Self {
        Self { input, pos: 0 }
    }

    fn parse(&mut self) -> Result<JsonValue, String> {
        let value = self.parse_value()?;
        self.skip_ws();
        if self.pos == self.input.len() {
            Ok(value)
        } else {
            Err("trailing_json".to_string())
        }
    }

    fn parse_value(&mut self) -> Result<JsonValue, String> {
        self.skip_ws();
        match self.peek_char() {
            Some('"') => self.parse_string().map(JsonValue::String),
            Some('{') => self.parse_object(),
            Some('[') => self.parse_array(),
            Some('t') => {
                self.expect_literal("true")?;
                Ok(JsonValue::Bool)
            }
            Some('f') => {
                self.expect_literal("false")?;
                Ok(JsonValue::Bool)
            }
            Some('n') => {
                self.expect_literal("null")?;
                Ok(JsonValue::Null)
            }
            Some('-') | Some('0'..='9') => self.parse_number().map(JsonValue::Number),
            _ => Err("invalid_json".to_string()),
        }
    }

    fn parse_object(&mut self) -> Result<JsonValue, String> {
        self.expect_char('{')?;
        let mut fields = Vec::new();
        loop {
            self.skip_ws();
            if self.consume_char('}') {
                break;
            }
            let key = self.parse_string()?;
            self.skip_ws();
            self.expect_char(':')?;
            let value = self.parse_value()?;
            fields.push((key, value));
            self.skip_ws();
            if self.consume_char('}') {
                break;
            }
            self.expect_char(',')?;
        }
        Ok(JsonValue::Object(fields))
    }

    fn parse_array(&mut self) -> Result<JsonValue, String> {
        self.expect_char('[')?;
        let mut values = Vec::new();
        loop {
            self.skip_ws();
            if self.consume_char(']') {
                break;
            }
            values.push(self.parse_value()?);
            self.skip_ws();
            if self.consume_char(']') {
                break;
            }
            self.expect_char(',')?;
        }
        Ok(JsonValue::Array(values))
    }

    fn parse_string(&mut self) -> Result<String, String> {
        self.expect_char('"')?;
        let mut out = String::new();
        loop {
            let ch = self
                .next_char()
                .ok_or_else(|| "unterminated_string".to_string())?;
            match ch {
                '"' => break,
                '\\' => {
                    let escaped = self
                        .next_char()
                        .ok_or_else(|| "unterminated_escape".to_string())?;
                    match escaped {
                        '"' => out.push('"'),
                        '\\' => out.push('\\'),
                        '/' => out.push('/'),
                        'b' => out.push('\u{08}'),
                        'f' => out.push('\u{0c}'),
                        'n' => out.push('\n'),
                        'r' => out.push('\r'),
                        't' => out.push('\t'),
                        'u' => out.push(self.parse_unicode_escape()?),
                        _ => return Err("invalid_escape".to_string()),
                    }
                }
                ch if ch < ' ' => return Err("invalid_string".to_string()),
                ch => out.push(ch),
            }
        }
        Ok(out)
    }

    fn parse_unicode_escape(&mut self) -> Result<char, String> {
        if self.pos + 4 > self.input.len() {
            return Err("invalid_unicode_escape".to_string());
        }
        let digits = &self.input[self.pos..self.pos + 4];
        if !digits.chars().all(|ch| ch.is_ascii_hexdigit()) {
            return Err("invalid_unicode_escape".to_string());
        }
        self.pos += 4;
        let code = u32::from_str_radix(digits, 16).map_err(|_| "invalid_unicode_escape")?;
        char::from_u32(code).ok_or_else(|| "invalid_unicode_escape".to_string())
    }

    fn parse_number(&mut self) -> Result<i64, String> {
        let start = self.pos;
        let _ = self.consume_char('-');
        self.consume_digits();
        if self.pos == start || self.input[start..self.pos] == *"-" {
            return Err("invalid_number".to_string());
        }
        self.input[start..self.pos]
            .parse::<i64>()
            .map_err(|_| "invalid_number".to_string())
    }

    fn consume_digits(&mut self) {
        while matches!(self.peek_char(), Some('0'..='9')) {
            let _ = self.next_char();
        }
    }

    fn expect_literal(&mut self, literal: &str) -> Result<(), String> {
        if self.input[self.pos..].starts_with(literal) {
            self.pos += literal.len();
            Ok(())
        } else {
            Err("invalid_json".to_string())
        }
    }

    fn expect_char(&mut self, expected: char) -> Result<(), String> {
        match self.next_char() {
            Some(ch) if ch == expected => Ok(()),
            _ => Err("invalid_json".to_string()),
        }
    }

    fn consume_char(&mut self, expected: char) -> bool {
        if self.peek_char() == Some(expected) {
            let _ = self.next_char();
            true
        } else {
            false
        }
    }

    fn skip_ws(&mut self) {
        while matches!(self.peek_char(), Some(' ' | '\n' | '\r' | '\t')) {
            let _ = self.next_char();
        }
    }

    fn peek_char(&self) -> Option<char> {
        self.input[self.pos..].chars().next()
    }

    fn next_char(&mut self) -> Option<char> {
        let ch = self.peek_char()?;
        self.pos += ch.len_utf8();
        Some(ch)
    }
}
