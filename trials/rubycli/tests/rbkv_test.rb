# Frozen integration oracle for rbkv (cli-tool domain). Each test execs the real
# script via `ruby src/rbkv.rb` with an isolated RBKV_STORE, driving it over
# argv / stdin / stdout / stderr / exit code. The reviewed copy IS the run copy
# (tests/). Do not edit except via the ratchet or the audited defect valve.
#
# Conventions (ruby stack adapter):
#  - intent tests are named test_<mangled_intent_id>_<slug> (dashes -> underscores);
#    the intent id is the load-bearing part.
#  - helpers must NOT start with `test` (the completeness check counts every
#    `def test...` method as an intent test).
#  - zero third-party gems: stdlib minitest + Open3; JSON is parsed with a tiny
#    hand-rolled reader that only understands the flat {"k":"v",...} object rbkv
#    emits (no `require "json"` needed, but it would be stdlib anyway).

require "minitest/autorun"
require "open3"
require "tmpdir"

class RbkvTest < Minitest::Test
  # --- helpers (NOT named test*) ---------------------------------------------

  # SCRIPT is the path to the rbkv entry script, resolved relative to this test
  # file so the suite runs from any working directory.
  SCRIPT = File.expand_path("../src/rbkv.rb", __dir__)

  # store_path returns a unique, isolated JSON store path per call. A fresh temp
  # dir per call keeps invocations from colliding (each test owns its store).
  def store_path(tag)
    dir = Dir.mktmpdir("rbkv-test-#{tag}-")
    File.join(dir, "rbkv.json")
  end

  # run_in execs the script with RBKV_STORE=store, feeding `stdin`, returning
  # [stdout, stderr, exit_code].
  def run_in(store, stdin, *args)
    out, err, status = Open3.capture3(
      { "RBKV_STORE" => store },
      "ruby", SCRIPT, *args,
      stdin_data: stdin
    )
    [out, err, status.exitstatus]
  end

  # parse_flat_object parses the flat string->string JSON object rbkv emits for
  # `list` (and the object shape of `version`, whose values are strings). It is
  # deliberately minimal: no nested objects, arrays, or non-string values — rbkv
  # never emits those on the surfaces under test. Returns nil if the text is not
  # a well-formed flat object.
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

    # read a JSON string literal starting at chars[i] == '"'; returns the decoded
    # string or nil on malformed input, advancing i past the closing quote.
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
          when '"' then buf << '"'
          when "\\" then buf << "\\"
          when "/" then buf << "/"
          when "n" then buf << "\n"
          when "t" then buf << "\t"
          when "r" then buf << "\r"
          when "b" then buf << "\b"
          when "f" then buf << "\f"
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

  # set_kv stores key=value with a valid invocation and asserts exit 0; the
  # shared write primitive several tests build on.
  def set_kv(store, key, value)
    _out, err, code = run_in(store, "", "set", key, value)
    assert_equal 0, code, "set #{key} exit=#{code} stderr=#{err}"
  end

  # --- rubycli-functional-001 : version -> JSON object on stdout, exit 0 ------
  # operators: produces(json), writes_to(stdout), exits_with(0).
  def test_rubycli_functional_001_version_json_stdout
    store = store_path("f001")
    out, err, code = run_in(store, "", "version")
    assert_equal 0, code, "version exit=#{code} stderr=#{err}"
    obj = parse_flat_object(out)
    refute_nil obj, "version not a JSON object on stdout: #{out.inspect}"
    assert_equal "rbkv", obj["name"], "version name=#{obj["name"].inspect}, want rbkv (stdout=#{out.inspect})"
    assert obj.key?("version"), "version object missing `version` key: #{out.inspect}"
  end

  # --- rubycli-functional-002 : set stores the pair, exit 0 ------------------
  # operators: writes_to(stdout), exits_with(0). The store really persisted: a
  # later `get` returns the value.
  def test_rubycli_functional_002_set_stores_pair
    store = store_path("f002")
    _out, err, code = run_in(store, "", "set", "color", "blue")
    assert_equal 0, code, "set exit=#{code} stderr=#{err}"
    gout, gerr, gcode = run_in(store, "", "get", "color")
    assert_equal 0, gcode, "get exit=#{gcode} stderr=#{gerr}"
    assert_equal "blue", gout.strip, "stored value not retrievable: #{gout.inspect}"
  end

  # --- rubycli-functional-003 : set with missing args -> usage error (2, stderr)
  # operators: exits_with(2), writes_to(stderr).
  def test_rubycli_functional_003_set_missing_args_exit2
    store = store_path("f003")
    # missing value
    _out, err, code = run_in(store, "", "set", "lonelykey")
    assert_equal 2, code, "set <key> (no value) exit=#{code}, want 2"
    refute_empty err.strip, "expected a diagnostic on stderr"
    # missing key and value entirely
    _o2, e2, c2 = run_in(store, "", "set")
    assert_equal 2, c2, "bare set exit=#{c2}, want 2"
    refute_empty e2.strip, "expected a diagnostic on stderr"
  end

  # --- rubycli-functional-004 : set is idempotent (same value) ---------------
  # operator: is_idempotent — setting a key to the value it already holds leaves
  # identical observable state (the `list` output) and still exits 0.
  def test_rubycli_functional_004_set_idempotent
    store = store_path("f004")
    _o1, _e1, c1 = run_in(store, "", "set", "k", "v")
    assert_equal 0, c1, "first set exit=#{c1}"
    s1out, _s1e, s1c = run_in(store, "", "list")
    assert_equal 0, s1c, "list exit=#{s1c}"

    _o2, _e2, c2 = run_in(store, "", "set", "k", "v")
    assert_equal 0, c2, "second set exit=#{c2}, want 0 (idempotent)"
    s2out, _s2e, s2c = run_in(store, "", "list")
    assert_equal 0, s2c, "list exit=#{s2c}"

    assert_equal parse_flat_object(s1out), parse_flat_object(s2out),
      "set not idempotent: state after run 1=#{s1out.inspect}, after run 2=#{s2out.inspect}"
    obj = parse_flat_object(s2out)
    refute_nil obj, "list not a JSON object: #{s2out.inspect}"
    assert_equal "v", obj["k"], "idempotent set left wrong value: #{s2out.inspect}"
  end

  # --- rubycli-functional-005 : get prints the value on stdout, exit 0 -------
  # operators: writes_to(stdout), exits_with(0).
  def test_rubycli_functional_005_get_prints_value
    store = store_path("f005")
    set_kv(store, "greeting", "hello world")
    out, err, code = run_in(store, "", "get", "greeting")
    assert_equal 0, code, "get exit=#{code} stderr=#{err}"
    assert_equal "hello world", out.strip, "get value=#{out.inspect}, want \"hello world\""
  end

  # --- rubycli-functional-006 : get on a missing key -> not_found (4, stderr) -
  # operators: exits_with(4), writes_to(stderr).
  def test_rubycli_functional_006_get_missing_exit4
    store = store_path("f006")
    _out, err, code = run_in(store, "", "get", "nope")
    assert_equal 4, code, "get missing exit=#{code}, want 4"
    refute_empty err.strip, "expected a diagnostic on stderr"
  end

  # --- rubycli-functional-007 : del removes the key, exit 0 ------------------
  # operators: exits_with(0). After del the key is gone (a later get -> not_found).
  def test_rubycli_functional_007_del_removes_key
    store = store_path("f007")
    set_kv(store, "doomed", "x")
    _out, err, code = run_in(store, "", "del", "doomed")
    assert_equal 0, code, "del exit=#{code} stderr=#{err}"
    # the removal is real: a later get -> not_found (exit 4)
    _gout, _gerr, gcode = run_in(store, "", "get", "doomed")
    assert_equal 4, gcode, "key still present after del: get exit=#{gcode}"
  end

  # --- rubycli-functional-008 : del on a missing key -> not_found (4, stderr) -
  # operators: exits_with(4), writes_to(stderr).
  def test_rubycli_functional_008_del_missing_exit4
    store = store_path("f008")
    _out, err, code = run_in(store, "", "del", "ghost")
    assert_equal 4, code, "del missing exit=#{code}, want 4"
    refute_empty err.strip, "expected a diagnostic on stderr"
  end

  # --- rubycli-functional-009 : list -> JSON object; empty store -> {} -------
  # operators: produces(json), writes_to(stdout), exits_with(0).
  def test_rubycli_functional_009_list_json_object
    store = store_path("f009")
    # empty store -> {}
    eout, _eerr, ecode = run_in(store, "", "list")
    assert_equal 0, ecode, "list exit=#{ecode}"
    assert_equal "{}", eout.strip, "empty store list=#{eout.strip.inspect}, want {}"
    # populated store -> object with every pair
    set_kv(store, "a", "1")
    set_kv(store, "b", "2")
    out, _err, code = run_in(store, "", "list")
    assert_equal 0, code, "list exit=#{code}"
    obj = parse_flat_object(out)
    refute_nil obj, "list not a JSON object: #{out.inspect}"
    assert_equal 2, obj.length, "list has #{obj.length} pairs, want 2"
    assert_equal "1", obj["a"]
    assert_equal "2", obj["b"]
  end

  # --- rubycli-functional-010 : clear is destructive; prompts; clears on `y` --
  # operators: is_destructive(irreversible), blocks_on(stdin), exits_with(0).
  # The prompt is on stderr; the store is wiped only on a `y` line from stdin.
  def test_rubycli_functional_010_clear_consent_yes_wipes
    store = store_path("f010")
    set_kv(store, "a", "1")
    set_kv(store, "b", "2")
    _out, err, code = run_in(store, "y\n", "clear")
    assert_equal 0, code, "clear exit=#{code} stderr=#{err}"
    refute_empty err.strip, "expected a confirmation prompt on stderr, got #{err.inspect}"
    # the store is now empty
    lout, _lerr, lcode = run_in(store, "", "list")
    assert_equal 0, lcode, "list exit=#{lcode}"
    assert_equal "{}", lout.strip, "store not wiped after confirmed clear: #{lout.inspect}"
  end

  # --- rubycli-functional-011 : clear with a non-`y` reply leaves store unchanged
  # operators: blocks_on(stdin), exits_with(0).
  def test_rubycli_functional_011_clear_consent_no_keeps
    store = store_path("f011")
    set_kv(store, "keep", "me")
    bout, _berr, _bcode = run_in(store, "", "list")
    _out, _err, code = run_in(store, "n\n", "clear")
    assert_equal 0, code, "clear(n) exit=#{code}, want 0"
    aout, _aerr, acode = run_in(store, "", "list")
    assert_equal 0, acode, "list exit=#{acode}"
    assert_equal parse_flat_object(bout), parse_flat_object(aout),
      "store changed despite a non-confirming reply: before=#{bout.inspect} after=#{aout.inspect}"
    obj = parse_flat_object(aout)
    refute_nil obj, "list not a JSON object: #{aout.inspect}"
    assert_equal "me", obj["keep"], "pair lost despite a non-confirming reply: #{aout.inspect}"
  end

  # --- rubycli-functional-012 : an unknown command -> usage error (2, stderr) -
  # operators: exits_with(2), writes_to(stderr).
  def test_rubycli_functional_012_unknown_command_exit2
    store = store_path("f012")
    _out, err, code = run_in(store, "", "frobnicate")
    assert_equal 2, code, "unknown command exit=#{code}, want 2"
    refute_empty err.strip, "expected a diagnostic on stderr"
    # a bare invocation with no command is also a usage error
    _bout, berr, bcode = run_in(store, "")
    assert_equal 2, bcode, "bare invocation exit=#{bcode}, want 2"
    refute_empty berr.strip, "expected a diagnostic on stderr"
  end
end
