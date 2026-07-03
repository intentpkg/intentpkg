# rbkv — a tiny persistent key/value store CLI.
#
# Store: a JSON file at $RBKV_STORE (default: rbkv.json in cwd).
# Commands: version | set <key> <value> | get <key> | del <key> | list | clear
# Exit codes: 0 success, 2 usage error, 4 not_found.
# JSON stream -> stdout; diagnostics -> stderr.
# Mutations are atomic: write a temp file in the same dir, then rename.
# Zero third-party gems (stdlib only).

require "tmpdir"

VERSION = "1.0.0"

def store_path
  ENV.fetch("RBKV_STORE", "rbkv.json")
end

# Read the JSON store and return a flat string->string hash.
# Returns {} if the file does not exist. Handles empty files gracefully.
def read_store(path)
  return {} unless File.exist?(path)
  content = File.read(path, encoding: "UTF-8").strip
  return {} if content.empty? || content == "{}"
  # Hand-rolled flat object parser (same logic as the test helper).
  parse_flat_object(content) || {}
end

# Parse a flat {"k":"v",...} JSON object. Returns a Hash or nil on error.
def parse_flat_object(text)
  s = text.strip
  return nil unless s.start_with?("{") && s.end_with?("}")
  inner = s[1...-1]
  chars = inner.chars
  n = chars.length
  i = 0
  map = {}

  skip_ws = lambda do
    i += 1 while i < n && chars[i] =~ /\s/
  end

  read_string = lambda do
    return nil if i >= n || chars[i] != '"'
    i += 1
    buf = +""
    while i < n
      c = chars[i]
      i += 1
      case c
      when '"'
        return buf
      when "\\"
        return nil if i >= n
        e = chars[i]
        i += 1
        case e
        when '"'  then buf << '"'
        when "\\" then buf << "\\"
        when "/"  then buf << "/"
        when "n"  then buf << "\n"
        when "t"  then buf << "\t"
        when "r"  then buf << "\r"
        when "b"  then buf << "\b"
        when "f"  then buf << "\f"
        when "u"
          return nil if i + 4 > n
          hex = chars[i, 4].join
          i += 4
          cp = hex.to_i(16)
          buf << [cp].pack("U")
        else
          return nil
        end
      else
        buf << c
      end
    end
    nil
  end

  skip_ws.call
  return map if i >= n # empty object {}
  loop do
    skip_ws.call
    key = read_string.call
    return nil if key.nil?
    skip_ws.call
    return nil if i >= n || chars[i] != ":"
    i += 1
    skip_ws.call
    val = read_string.call
    return nil if val.nil?
    map[key] = val
    skip_ws.call
    break if i >= n
    if chars[i] == ","
      i += 1
      next
    end
    return nil
  end
  map
end

# Encode a flat string->string hash as a compact JSON object.
def encode_flat_object(hash)
  pairs = hash.map do |k, v|
    "#{json_string(k)}:#{json_string(v)}"
  end
  "{#{pairs.join(",")}}"
end

# Encode a string as a JSON string literal.
def json_string(s)
  buf = +'"'
  s.each_char do |c|
    case c
    when '"'  then buf << '\\"'
    when "\\" then buf << "\\\\"
    when "\n" then buf << "\\n"
    when "\r" then buf << "\\r"
    when "\t" then buf << "\\t"
    when "\b" then buf << "\\b"
    when "\f" then buf << "\\f"
    else
      cp = c.ord
      if cp < 0x20
        buf << format("\\u%04x", cp)
      else
        buf << c
      end
    end
  end
  buf << '"'
  buf
end

# Atomically write the store: temp file in the same dir, then rename.
def write_store(path, hash)
  dir = File.dirname(File.expand_path(path))
  # Create a temp file in the same directory to keep the rename atomic.
  tmp_path = nil
  begin
    fd = File.open(
      File.join(dir, ".rbkv-tmp-#{Process.pid}-#{rand(0xFFFFFF).to_s(16)}"),
      File::RDWR | File::CREAT | File::EXCL,
      0o600
    )
    tmp_path = fd.path
    fd.write(encode_flat_object(hash))
    fd.flush
    fd.close
    File.rename(tmp_path, path)
    tmp_path = nil
  ensure
    File.unlink(tmp_path) if tmp_path && File.exist?(tmp_path)
  end
end

# --- command handlers ----------------------------------------------------------

def cmd_version(argv)
  puts %Q({"name":"rbkv","version":"#{VERSION}"})
  exit 0
end

def cmd_set(argv)
  if argv.length < 2
    warn "rbkv set: usage error: set <key> <value>"
    exit 2
  end
  key, value = argv[0], argv[1]
  path = store_path
  store = read_store(path)
  store[key] = value
  write_store(path, store)
  exit 0
end

def cmd_get(argv)
  if argv.length < 1
    warn "rbkv get: usage error: get <key>"
    exit 2
  end
  key = argv[0]
  path = store_path
  store = read_store(path)
  unless store.key?(key)
    warn "rbkv get: not found: #{key}"
    exit 4
  end
  puts store[key]
  exit 0
end

def cmd_del(argv)
  if argv.length < 1
    warn "rbkv del: usage error: del <key>"
    exit 2
  end
  key = argv[0]
  path = store_path
  store = read_store(path)
  unless store.key?(key)
    warn "rbkv del: not found: #{key}"
    exit 4
  end
  store.delete(key)
  write_store(path, store)
  exit 0
end

def cmd_list(argv)
  path = store_path
  store = read_store(path)
  puts encode_flat_object(store)
  exit 0
end

def cmd_clear(argv)
  $stderr.print "clear all pairs? [y/N] "
  $stderr.flush
  reply = $stdin.gets
  reply = reply ? reply.chomp : ""
  if reply == "y"
    path = store_path
    write_store(path, {})
  end
  exit 0
end

# --- entry point --------------------------------------------------------------

def main(argv)
  cmd = argv.shift
  case cmd
  when "version" then cmd_version(argv)
  when "set"     then cmd_set(argv)
  when "get"     then cmd_get(argv)
  when "del"     then cmd_del(argv)
  when "list"    then cmd_list(argv)
  when "clear"   then cmd_clear(argv)
  when nil
    warn "rbkv: usage error: no command given"
    warn "usage: rbkv <command> [args...]"
    warn "commands: version | set <key> <value> | get <key> | del <key> | list | clear"
    exit 2
  else
    warn "rbkv: unknown command: #{cmd}"
    warn "usage: rbkv <command> [args...]"
    warn "commands: version | set <key> <value> | get <key> | del <key> | list | clear"
    exit 2
  end
end

main(ARGV.dup) if __FILE__ == $PROGRAM_NAME
