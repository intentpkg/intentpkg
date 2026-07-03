# Frozen e2e oracle for pykv (cli-tool domain). Each test execs the real CLI as a
# SUBPROCESS via `python3 src/pykv.py ...` with an isolated PYKV_STORE, driving it
# over argv / stdin / stdout / stderr / exit code. The reviewed copy IS the run
# copy (the canonical tests/ tree). Do not edit except via the ratchet or the
# audited defect valve.
#
# Conventions (python stack adapter):
#  - tests exercise the CLI as a subprocess, never by importing the impl, so exit
#    codes, stdout/stderr separation, and stdin/blocking behavior are observed at
#    the process boundary.
#  - each intent test is a method test_<mangled_intent_id>_<slug> on
#    unittest.TestCase (dashes -> underscores); the intent id is the load-bearing
#    part. helpers must NOT start with `test`.
#  - zero third-party packages: stdlib unittest + json only.

import json
import os
import subprocess
import sys
import tempfile
import unittest

# The impl entry, resolved relative to the trial root (tests run from the module
# root, where `python3 -m unittest discover -s tests` is invoked).
HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
SCRIPT = os.path.join(ROOT, "src", "pykv.py")


# --- helpers (NOT named test*) -----------------------------------------------


class _Out:
    """Outcome of one CLI invocation: stdout, stderr, exit code."""

    def __init__(self, stdout, stderr, code):
        self.stdout = stdout
        self.stderr = stderr
        self.code = code


def run_in(store, stdin, *args):
    """Exec the CLI with PYKV_STORE=store, feeding `stdin`, returning captured
    stdout/stderr and the exit code."""
    env = dict(os.environ)
    env["PYKV_STORE"] = store
    proc = subprocess.run(
        [sys.executable, SCRIPT, *args],
        input=stdin,
        capture_output=True,
        text=True,
        env=env,
    )
    return _Out(proc.stdout, proc.stderr, proc.returncode)


def parse_object(text):
    """Parse the JSON object the CLI emits (list / version). Returns the dict, or
    None if the text is not a well-formed JSON object."""
    try:
        obj = json.loads(text)
    except (ValueError, TypeError):
        return None
    if not isinstance(obj, dict):
        return None
    return obj


# --- pycli-functional-001 : version -> JSON object on stdout, exit 0 ----------
# operators: produces(json), writes_to(stdout), exits_with(0).
class PykvTest(unittest.TestCase):
    def setUp(self):
        self._dir = tempfile.mkdtemp(prefix="pykv-test-")
        self.store = os.path.join(self._dir, "pykv.json")

    def tearDown(self):
        try:
            if os.path.exists(self.store):
                os.remove(self.store)
            os.rmdir(self._dir)
        except OSError:
            pass

    def set_kv(self, key, value):
        """Store key=value with a valid invocation and assert exit 0; the shared
        write primitive several tests build on. (NOT a test method.)"""
        r = run_in(self.store, "", "set", key, value)
        self.assertEqual(r.code, 0, "set %s exit=%d stderr=%s" % (key, r.code, r.stderr))

    def test_pycli_functional_001_version_json_stdout(self):
        r = run_in(self.store, "", "version")
        self.assertEqual(r.code, 0, "version exit=%d stderr=%s" % (r.code, r.stderr))
        obj = parse_object(r.stdout)
        self.assertIsNotNone(obj, "version not a JSON object on stdout: %r" % r.stdout)
        self.assertEqual(
            obj.get("name"), "pykv", "version name=%r, want pykv (stdout=%r)" % (obj.get("name"), r.stdout)
        )
        self.assertIn("version", obj, "version object missing `version` key: %r" % r.stdout)

    # --- pycli-functional-002 : set stores the pair, exit 0 ------------------
    # operators: writes_to(stdout), exits_with(0). The store really persisted: a
    # later `get` returns the value.
    def test_pycli_functional_002_set_stores_pair(self):
        r = run_in(self.store, "", "set", "color", "blue")
        self.assertEqual(r.code, 0, "set exit=%d stderr=%s" % (r.code, r.stderr))
        g = run_in(self.store, "", "get", "color")
        self.assertEqual(g.code, 0, "get exit=%d stderr=%s" % (g.code, g.stderr))
        self.assertEqual(g.stdout.strip(), "blue", "stored value not retrievable: %r" % g.stdout)

    # --- pycli-functional-003 : set with missing args -> usage error (2, stderr)
    # operators: exits_with(2), writes_to(stderr).
    def test_pycli_functional_003_set_missing_args_exit2(self):
        # missing value
        r = run_in(self.store, "", "set", "lonelykey")
        self.assertEqual(r.code, 2, "set <key> (no value) exit=%d, want 2" % r.code)
        self.assertNotEqual(r.stderr.strip(), "", "expected a diagnostic on stderr")
        # missing key and value entirely
        r2 = run_in(self.store, "", "set")
        self.assertEqual(r2.code, 2, "bare set exit=%d, want 2" % r2.code)
        self.assertNotEqual(r2.stderr.strip(), "", "expected a diagnostic on stderr")

    # --- pycli-functional-004 : set is idempotent (same value) --------------
    # operator: is_idempotent — setting a key to the value it already holds leaves
    # identical observable state (the `list` output) and still exits 0.
    def test_pycli_functional_004_set_idempotent(self):
        r1 = run_in(self.store, "", "set", "k", "v")
        self.assertEqual(r1.code, 0, "first set exit=%d" % r1.code)
        state1 = run_in(self.store, "", "list")
        self.assertEqual(state1.code, 0, "list exit=%d" % state1.code)

        r2 = run_in(self.store, "", "set", "k", "v")
        self.assertEqual(r2.code, 0, "second set exit=%d, want 0 (idempotent)" % r2.code)
        state2 = run_in(self.store, "", "list")
        self.assertEqual(state2.code, 0, "list exit=%d" % state2.code)

        self.assertEqual(
            parse_object(state1.stdout),
            parse_object(state2.stdout),
            "set not idempotent: state1=%r state2=%r" % (state1.stdout, state2.stdout),
        )
        obj = parse_object(state2.stdout)
        self.assertIsNotNone(obj, "list not a JSON object: %r" % state2.stdout)
        self.assertEqual(obj.get("k"), "v", "idempotent set left wrong value: %r" % state2.stdout)

    # --- pycli-functional-005 : get prints the value on stdout, exit 0 ------
    # operators: writes_to(stdout), exits_with(0).
    def test_pycli_functional_005_get_prints_value(self):
        self.set_kv("greeting", "hello world")
        r = run_in(self.store, "", "get", "greeting")
        self.assertEqual(r.code, 0, "get exit=%d stderr=%s" % (r.code, r.stderr))
        self.assertEqual(r.stdout.strip(), "hello world", 'get value=%r, want "hello world"' % r.stdout)

    # --- pycli-functional-006 : get on a missing key -> not_found (4, stderr)
    # operators: exits_with(4), writes_to(stderr).
    def test_pycli_functional_006_get_missing_exit4(self):
        r = run_in(self.store, "", "get", "nope")
        self.assertEqual(r.code, 4, "get missing exit=%d, want 4" % r.code)
        self.assertNotEqual(r.stderr.strip(), "", "expected a diagnostic on stderr")

    # --- pycli-functional-007 : del removes the key, exit 0 -----------------
    # operators: exits_with(0). After del the key is gone (a later get -> not_found).
    def test_pycli_functional_007_del_removes_key(self):
        self.set_kv("doomed", "x")
        r = run_in(self.store, "", "del", "doomed")
        self.assertEqual(r.code, 0, "del exit=%d stderr=%s" % (r.code, r.stderr))
        # the removal is real: a later get -> not_found (exit 4)
        g = run_in(self.store, "", "get", "doomed")
        self.assertEqual(g.code, 4, "key still present after del: get exit=%d" % g.code)

    # --- pycli-functional-008 : del on a missing key -> not_found (4, stderr)
    # operators: exits_with(4), writes_to(stderr).
    def test_pycli_functional_008_del_missing_exit4(self):
        r = run_in(self.store, "", "del", "ghost")
        self.assertEqual(r.code, 4, "del missing exit=%d, want 4" % r.code)
        self.assertNotEqual(r.stderr.strip(), "", "expected a diagnostic on stderr")

    # --- pycli-functional-009 : list -> JSON object; empty store -> {} ------
    # operators: produces(json), writes_to(stdout), exits_with(0).
    def test_pycli_functional_009_list_json_object(self):
        # empty store -> {}
        empty = run_in(self.store, "", "list")
        self.assertEqual(empty.code, 0, "list exit=%d" % empty.code)
        self.assertEqual(empty.stdout.strip(), "{}", "empty store list=%r, want {}" % empty.stdout.strip())
        # populated store -> object with every pair
        self.set_kv("a", "1")
        self.set_kv("b", "2")
        r = run_in(self.store, "", "list")
        self.assertEqual(r.code, 0, "list exit=%d" % r.code)
        obj = parse_object(r.stdout)
        self.assertIsNotNone(obj, "list not a JSON object: %r" % r.stdout)
        self.assertEqual(len(obj), 2, "list has %d pairs, want 2" % len(obj))
        self.assertEqual(obj.get("a"), "1")
        self.assertEqual(obj.get("b"), "2")

    # --- pycli-functional-010 : clear is destructive; prompts; clears on `y` -
    # operators: is_destructive(irreversible), blocks_on(stdin), exits_with(0). The
    # prompt is on stderr; the store is wiped only on a `y` line from stdin.
    def test_pycli_functional_010_clear_consent_yes_wipes(self):
        self.set_kv("a", "1")
        self.set_kv("b", "2")
        r = run_in(self.store, "y\n", "clear")
        self.assertEqual(r.code, 0, "clear exit=%d stderr=%s" % (r.code, r.stderr))
        self.assertNotEqual(r.stderr.strip(), "", "expected a confirmation prompt on stderr, got %r" % r.stderr)
        # the store is now empty
        l = run_in(self.store, "", "list")
        self.assertEqual(l.code, 0, "list exit=%d" % l.code)
        self.assertEqual(l.stdout.strip(), "{}", "store not wiped after confirmed clear: %r" % l.stdout)

    # --- pycli-functional-011 : clear with a non-`y` reply leaves store unchanged
    # operators: blocks_on(stdin), exits_with(0).
    def test_pycli_functional_011_clear_consent_no_keeps(self):
        self.set_kv("keep", "me")
        before = run_in(self.store, "", "list")
        r = run_in(self.store, "n\n", "clear")
        self.assertEqual(r.code, 0, "clear(n) exit=%d, want 0" % r.code)
        after = run_in(self.store, "", "list")
        self.assertEqual(after.code, 0, "list exit=%d" % after.code)
        self.assertEqual(
            parse_object(before.stdout),
            parse_object(after.stdout),
            "store changed despite a non-confirming reply: before=%r after=%r" % (before.stdout, after.stdout),
        )
        obj = parse_object(after.stdout)
        self.assertIsNotNone(obj, "list not a JSON object: %r" % after.stdout)
        self.assertEqual(obj.get("keep"), "me", "pair lost despite a non-confirming reply: %r" % after.stdout)

    # --- pycli-functional-012 : an unknown command -> usage error (2, stderr) -
    # operators: exits_with(2), writes_to(stderr).
    def test_pycli_functional_012_unknown_command_exit2(self):
        r = run_in(self.store, "", "frobnicate")
        self.assertEqual(r.code, 2, "unknown command exit=%d, want 2" % r.code)
        self.assertNotEqual(r.stderr.strip(), "", "expected a diagnostic on stderr")
        # a bare invocation with no command is also a usage error
        bare = run_in(self.store, "")
        self.assertEqual(bare.code, 2, "bare invocation exit=%d, want 2" % bare.code)
        self.assertNotEqual(bare.stderr.strip(), "", "expected a diagnostic on stderr")


if __name__ == "__main__":
    unittest.main()
