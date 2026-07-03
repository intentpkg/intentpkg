use std::collections::BTreeMap;
use std::env;
use std::fs::{self, File, OpenOptions};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::process;
use std::time::{SystemTime, UNIX_EPOCH};

const VERSION: &str = env!("CARGO_PKG_VERSION");

type Store = BTreeMap<String, String>;

fn main() {
    let code = match run() {
        Ok(()) => 0,
        Err(err) => {
            eprintln!("{}", err.message);
            err.code
        }
    };
    process::exit(code);
}

fn run() -> Result<(), AppError> {
    let mut args = env::args().skip(1);
    let Some(command) = args.next() else {
        return Err(AppError::usage(
            "usage: rkv <version|set|get|del|list|clear>",
        ));
    };
    let rest: Vec<String> = args.collect();

    match command.as_str() {
        "version" => {
            expect_exact(&rest, 0, "usage: rkv version")?;
            println!("{{\"name\":\"rkv\",\"version\":{}}}", json_string(VERSION));
            Ok(())
        }
        "set" => {
            expect_exact(&rest, 2, "usage: rkv set <key> <value>")?;
            let mut store = read_store()?;
            store.insert(rest[0].clone(), rest[1].clone());
            write_store(&store)
        }
        "get" => {
            expect_exact(&rest, 1, "usage: rkv get <key>")?;
            let store = read_store()?;
            match store.get(&rest[0]) {
                Some(value) => {
                    println!("{}", value);
                    Ok(())
                }
                None => Err(AppError::not_found(format!("key not found: {}", rest[0]))),
            }
        }
        "del" => {
            expect_exact(&rest, 1, "usage: rkv del <key>")?;
            let mut store = read_store()?;
            if store.remove(&rest[0]).is_some() {
                write_store(&store)
            } else {
                Err(AppError::not_found(format!("key not found: {}", rest[0])))
            }
        }
        "list" => {
            expect_exact(&rest, 0, "usage: rkv list")?;
            let store = read_store()?;
            println!("{}", json_object(&store));
            Ok(())
        }
        "clear" => {
            expect_exact(&rest, 0, "usage: rkv clear")?;
            eprint!("clear all pairs? [y/N]");
            io::stderr()
                .flush()
                .map_err(|e| AppError::io("failed to write prompt", e))?;

            let mut reply = String::new();
            io::stdin()
                .read_line(&mut reply)
                .map_err(|e| AppError::io("failed to read confirmation", e))?;
            if reply.trim_end_matches(['\r', '\n']) == "y" {
                write_store(&Store::new())?;
            }
            Ok(())
        }
        _ => Err(AppError::usage(format!("unknown command: {}", command))),
    }
}

fn expect_exact(args: &[String], count: usize, usage: &'static str) -> Result<(), AppError> {
    if args.len() == count {
        Ok(())
    } else {
        Err(AppError::usage(usage))
    }
}

fn store_path() -> PathBuf {
    env::var_os("RKV_STORE")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("rkv.json"))
}

fn read_store() -> Result<Store, AppError> {
    let path = store_path();
    let mut text = String::new();

    match File::open(&path) {
        Ok(mut file) => {
            file.read_to_string(&mut text)
                .map_err(|e| AppError::io("failed to read store", e))?;
        }
        Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(Store::new()),
        Err(e) => return Err(AppError::io("failed to open store", e)),
    }

    parse_store(&text).map_err(AppError::usage)
}

fn write_store(store: &Store) -> Result<(), AppError> {
    let path = store_path();
    let parent = path
        .parent()
        .filter(|p| !p.as_os_str().is_empty())
        .unwrap_or(Path::new("."));
    fs::create_dir_all(parent).map_err(|e| AppError::io("failed to create store directory", e))?;

    let file_name = path
        .file_name()
        .and_then(|s| s.to_str())
        .unwrap_or("rkv.json");
    let unique = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    let tmp_path = parent.join(format!(".{}.{}.{}.tmp", file_name, process::id(), unique));

    let write_result = (|| -> Result<(), AppError> {
        let mut file = OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&tmp_path)
            .map_err(|e| AppError::io("failed to create temp store", e))?;
        file.write_all(json_object(store).as_bytes())
            .map_err(|e| AppError::io("failed to write temp store", e))?;
        file.write_all(b"\n")
            .map_err(|e| AppError::io("failed to write temp store", e))?;
        file.sync_all()
            .map_err(|e| AppError::io("failed to sync temp store", e))?;
        fs::rename(&tmp_path, &path).map_err(|e| AppError::io("failed to replace store", e))?;
        Ok(())
    })();

    if write_result.is_err() {
        let _ = fs::remove_file(&tmp_path);
    }

    write_result
}

fn json_object(store: &Store) -> String {
    let mut out = String::from("{");
    for (i, (key, value)) in store.iter().enumerate() {
        if i > 0 {
            out.push(',');
        }
        out.push_str(&json_string(key));
        out.push(':');
        out.push_str(&json_string(value));
    }
    out.push('}');
    out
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
            c if c < '\u{20}' => {
                out.push_str("\\u");
                out.push_str(&format!("{:04x}", c as u32));
            }
            c => out.push(c),
        }
    }
    out.push('"');
    out
}

fn parse_store(input: &str) -> Result<Store, String> {
    let mut parser = JsonParser::new(input);
    let store = parser.object()?;
    parser.skip_ws();
    if parser.is_done() {
        Ok(store)
    } else {
        Err("invalid store: trailing data".to_string())
    }
}

struct JsonParser<'a> {
    input: &'a str,
    pos: usize,
}

impl<'a> JsonParser<'a> {
    fn new(input: &'a str) -> Self {
        Self { input, pos: 0 }
    }

    fn object(&mut self) -> Result<Store, String> {
        let mut store = Store::new();
        self.skip_ws();
        self.expect(b'{')?;
        self.skip_ws();
        if self.consume(b'}') {
            return Ok(store);
        }

        loop {
            self.skip_ws();
            let key = self.string()?;
            self.skip_ws();
            self.expect(b':')?;
            self.skip_ws();
            let value = self.string()?;
            store.insert(key, value);
            self.skip_ws();
            if self.consume(b'}') {
                return Ok(store);
            }
            self.expect(b',')?;
        }
    }

    fn string(&mut self) -> Result<String, String> {
        self.expect(b'"')?;
        let mut out = String::new();

        while let Some(byte) = self.next_byte() {
            match byte {
                b'"' => return Ok(out),
                b'\\' => self.escape(&mut out)?,
                0x00..=0x1f => return Err("invalid store: control character in string".to_string()),
                _ => {
                    let start = self.pos - 1;
                    let ch = self.input[start..]
                        .chars()
                        .next()
                        .ok_or_else(|| "invalid store: bad string".to_string())?;
                    out.push(ch);
                    self.pos = start + ch.len_utf8();
                }
            }
        }

        Err("invalid store: unterminated string".to_string())
    }

    fn escape(&mut self, out: &mut String) -> Result<(), String> {
        let Some(byte) = self.next_byte() else {
            return Err("invalid store: unterminated escape".to_string());
        };

        match byte {
            b'"' => out.push('"'),
            b'\\' => out.push('\\'),
            b'/' => out.push('/'),
            b'b' => out.push('\u{08}'),
            b'f' => out.push('\u{0c}'),
            b'n' => out.push('\n'),
            b'r' => out.push('\r'),
            b't' => out.push('\t'),
            b'u' => {
                let first = self.hex4()?;
                if (0xd800..=0xdbff).contains(&first) {
                    let save = self.pos;
                    if self.consume(b'\\') && self.consume(b'u') {
                        let second = self.hex4()?;
                        if (0xdc00..=0xdfff).contains(&second) {
                            let high = first as u32 - 0xd800;
                            let low = second as u32 - 0xdc00;
                            let code = 0x10000 + ((high << 10) | low);
                            if let Some(ch) = char::from_u32(code) {
                                out.push(ch);
                                return Ok(());
                            }
                        }
                    }
                    self.pos = save;
                    return Err("invalid store: bad unicode surrogate".to_string());
                }
                if (0xdc00..=0xdfff).contains(&first) {
                    return Err("invalid store: bad unicode surrogate".to_string());
                }
                let Some(ch) = char::from_u32(first as u32) else {
                    return Err("invalid store: bad unicode escape".to_string());
                };
                out.push(ch);
            }
            _ => return Err("invalid store: bad escape".to_string()),
        }
        Ok(())
    }

    fn hex4(&mut self) -> Result<u16, String> {
        let mut value = 0u16;
        for _ in 0..4 {
            let Some(byte) = self.next_byte() else {
                return Err("invalid store: short unicode escape".to_string());
            };
            let digit = match byte {
                b'0'..=b'9' => byte - b'0',
                b'a'..=b'f' => byte - b'a' + 10,
                b'A'..=b'F' => byte - b'A' + 10,
                _ => return Err("invalid store: bad unicode escape".to_string()),
            };
            value = (value << 4) | u16::from(digit);
        }
        Ok(value)
    }

    fn skip_ws(&mut self) {
        while matches!(self.peek_byte(), Some(b' ' | b'\n' | b'\r' | b'\t')) {
            self.pos += 1;
        }
    }

    fn expect(&mut self, expected: u8) -> Result<(), String> {
        if self.consume(expected) {
            Ok(())
        } else {
            Err(format!("invalid store: expected '{}'", expected as char))
        }
    }

    fn consume(&mut self, expected: u8) -> bool {
        if self.peek_byte() == Some(expected) {
            self.pos += 1;
            true
        } else {
            false
        }
    }

    fn next_byte(&mut self) -> Option<u8> {
        let byte = self.peek_byte()?;
        self.pos += 1;
        Some(byte)
    }

    fn peek_byte(&self) -> Option<u8> {
        self.input.as_bytes().get(self.pos).copied()
    }

    fn is_done(&self) -> bool {
        self.pos == self.input.len()
    }
}

struct AppError {
    code: i32,
    message: String,
}

impl AppError {
    fn usage(message: impl Into<String>) -> Self {
        Self {
            code: 2,
            message: message.into(),
        }
    }

    fn not_found(message: impl Into<String>) -> Self {
        Self {
            code: 4,
            message: message.into(),
        }
    }

    fn io(context: &'static str, source: io::Error) -> Self {
        Self {
            code: 2,
            message: format!("{}: {}", context, source),
        }
    }
}
