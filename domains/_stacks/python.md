# python stack adapter

> language conventions for Python targets, stated once. domain files own
> *what* must be true; this file owns *how Python says it* — gate commands,
> the canonical test tree, the framework idiom, run shape, test naming.
> which gates fire is the operator escalation matrix's call
> (`domains/operators.md`); the shared structural rules live in
> `domains/common.md`.

source: ground truth is the green golden `trials/pycli/` (cli-tool). a stack
carries no verified claim until a green golden exists for it.

ledger stamp: a Python trial's `tests/intent-map.yaml` MUST set the top-level
`stack: python` (the driver's completeness check is stack-aware and defaults to
Go otherwise) and `suite.tree: tests`.

## compile gate

```
python3 -m compileall -q src tests
```

Python is not AOT-compiled, so the "compile gate" is a byte-compile / syntax
check of every module — `compileall` exits non-zero on a `SyntaxError` anywhere
under `src/` and `tests/`. run from the module root. paste the verbatim command
and output; an unrun gate fails closed.

## race gate

```
python3 -m unittest discover -s tests -p "*_test.py"
```

CPython's GIL serializes bytecode, so there is no data-race instrumentation to
run. the race gate's job here is *logical* races: when the spec's operators are
concurrent (`merges_responses`, `tolerates_partial_failure`, `times_out_in`) the
suite must include a **stress** test (many threads via `threading`, or
`concurrent.futures`) asserting an invariant no interleaving may break, and that
test running green IS the race-gate evidence pasted into the review block. a
plain CLI has no concurrency operators and triggers no race gate.

## test tree

one canonical location: `tests/` inside the module — `tests/*_test.py`. the
reviewed copy IS the run copy. `tests/intent-map.yaml` references the
`tests/*_test.py` paths directly, and `suite.tree: tests`.

> note: `tests/intent-map.yaml` is data; the discovery pattern `*_test.py`
> ignores it, so the ledger lives beside the oracles without being collected.

## framework

stdlib **`unittest`** — no third-party test runner (no pytest), keeping the
trial dependency-free. conventions:

- tests exercise the **CLI as a subprocess**, never by importing `main` —
  `subprocess.run([sys.executable, str(SCRIPT), ...], capture_output=True,
  text=True)` — so exit codes, stdout/stderr separation, and stdin/blocking
  behavior are observed at the process boundary. `SCRIPT` is the impl entry
  (`src/<name>.py`).
- each intent test is a **method** `def test_<intent_id>_<slug>(self)` on a
  `unittest.TestCase` subclass (the driver counts every `def test…`); helpers
  must NOT be named `test…`.
- services boot as a subprocess with `PORT=0` + a `LISTENING <host:port>` line
  on stdout; teardown terminates the child.

## test naming

`test_<intent_id>_<slug>` — dashes in intent ids map to underscores
(`pycli-functional-003` → `def test_pycli_functional_003_get_missing_key`). the
intent id is the load-bearing part; the slug is a behavior hint. snake_case
`test_` is the Python convention the driver keys on; advisory-only tests take a
`test_advisory_<intent_id>_…` name.

## run / packaging

- the impl is `src/<name>.py` (a `__main__`-guarded script) or a small package
  under `src/`; the CLI entry is `python3 src/<name>.py`.
- dependency-free by default (stdlib only); if a runtime dep is unavoidable it is
  pinned in `requirements.txt`, committed. there is no lockfile to pin otherwise.
- atomic writes use `tempfile` + `os.replace` (atomic rename), mirroring the Go
  and Rust goldens.

## static checks

`python3 -m compileall` is the required floor. cheap extras the build stage runs
when available, never installing them to do so: `ruff check` / `python3 -m
pyflakes` (lint) and `python3 -m mypy` (types). none substitutes for the stress
test where concurrency operators fire.

## verified status

Python is verified: `trials/pycli/` (cli-tool) is green under `intentpkg build`
and pinned in the regression suite (`regression/oracles.sha1`, run as
`polyglot:python:pycli`).
