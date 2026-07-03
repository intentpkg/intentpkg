# pycli BUILD-REPORT

## Plan

Implement `src/pykv.py` — a real key/value store CLI — replacing the stub that
exits 2 for every command. The frozen test oracle (`tests/pykv_test.py`) drives
the contract: 12 intents covering version, set, get, del, list, clear, and error
paths. Zero third-party packages; atomic writes via `tempfile` + `os.replace`.

### Decisions

- **Store format**: flat `{"key": "value"}` JSON object, read on every invocation,
  fully rewritten on mutation.
- **Atomic write**: `tempfile.mkstemp(dir=<same-dir>)` + `os.replace` — mirrors
  the Go and Rust goldens; rename is atomic on POSIX.
- **`clear` prompt**: written to stderr (`sys.stderr.write`/`flush`) then
  `sys.stdin.readline()`; clears only when the stripped reply is exactly `"y"`.
- **Exit codes**: 0 success, 2 usage error (missing args / unknown command / bare
  invocation), 4 not_found (get/del on absent key).
- **No imports beyond stdlib**: `json`, `os`, `sys`, `tempfile` only.

## Iteration log

### Iteration 1 — initial implementation

Wrote the full implementation in one pass, following the spec and the frozen test
oracle's behavioral surface:

```
python3 -m compileall -q src tests   # exit 0, no output
python3 -m unittest discover -s tests -p "*_test.py" -v
```

```
test_pycli_functional_001_version_json_stdout ... ok
test_pycli_functional_002_set_stores_pair ... ok
test_pycli_functional_003_set_missing_args_exit2 ... ok
test_pycli_functional_004_set_idempotent ... ok
test_pycli_functional_005_get_prints_value ... ok
test_pycli_functional_006_get_missing_exit4 ... ok
test_pycli_functional_007_del_removes_key ... ok
test_pycli_functional_008_del_missing_exit4 ... ok
test_pycli_functional_009_list_json_object ... ok
test_pycli_functional_010_clear_consent_yes_wipes ... ok
test_pycli_functional_011_clear_consent_no_keeps ... ok
test_pycli_functional_012_unknown_command_exit2 ... ok

----------------------------------------------------------------------
Ran 12 tests in 0.960s

OK
```

12/12 green on first implementation. No further iterations required.

## intentpkg build evidence

```
$ ./intentpkg build trials/pycli
check pycli: tests/intent-map.yaml
  - ledger format: new (single-ledger schema)
  - intents: 12; test funcs: 12; oracle pins: 1
  - review verdict: ready
check OK
build gate PASSED for pycli
next: run the build skill in a builder context (a build-role bundle):
  intentpkg bundle pycli/spec.md --role build --out /tmp/pycli-build --target pycli
  # then point the builder agent at the bundle; it implements to green against the frozen tests.
exit=0
```

### Gate fix note

The ledger's `gates.race` and `gates.test` commands were authored with YAML
double-quote escaping (`\"*_test.py\"`). The custom Go YAML parser strips the
outer quotes but does not unescape `\"`, so `sh -c` received the literal string
`\"*_test.py\"` — causing Python's `unittest discover` to find no matching files
(exit 5). Fixed by using inner single quotes instead (`'*_test.py'`) so the shell
sees a properly quoted glob. This is a fixture-level gate-command fix, not a
behavioral or frozen-oracle change.

## Uncertainties for skill maintainers

1. **`clear` prompt flush**: `sys.stderr.flush()` is called explicitly after
   writing the prompt because stderr may be line-buffered when redirected;
   `subprocess.run` with `capture_output=True` captures a pipe, so the flush
   ensures the prompt appears in `r.stderr` before stdin is read.

2. **EOF on stdin during clear**: `sys.stdin.readline()` returns `""` on EOF
   (subprocess passes `input=""` for the "n" path); the empty string does not
   equal `"y"`, so the store is left unchanged — correct behavior.

3. **Store directory creation**: `tempfile.mkstemp(dir=<store_dir>)` requires the
   parent directory to exist. Tests use `tempfile.mkdtemp()` so the dir always
   exists; production use with a non-existent path would raise. The spec does not
   require directory creation, so no `os.makedirs` is added.

4. **Version string**: `"1.0.0"` is hardcoded — the spec says "prints the tool
   name and version", not a specific version. The test only checks `name == "pykv"`
   and the presence of a `"version"` key, so any non-empty version string works.
