# ruby stack adapter

> language conventions for Ruby targets, stated once. domain files own *what*
> must be true; this file owns *how Ruby says it* — gate commands, the canonical
> test tree, the framework idiom, run shape, test naming. which gates fire is the
> operator escalation matrix's call (`domains/operators.md`); the shared
> structural rules live in `domains/common.md`.

source: ground truth is the green golden `trials/rubycli/` (cli-tool). a stack
carries no verified claim until a green golden exists for it.

ledger stamp: a Ruby trial's `tests/intent-map.yaml` MUST set the top-level
`stack: ruby` (the driver's completeness check is stack-aware and defaults to Go
otherwise) and `suite.tree: tests`.

## compile gate

```
ruby -c src/<name>.rb
```

Ruby is not AOT-compiled, so the "compile gate" is `ruby -c` (parse/syntax
check; prints `Syntax OK`, exits non-zero on a parse error). check the entry
file (and any additional `src/*.rb`); the test gate parses the test files when it
loads them. run from the module root; paste the verbatim command and output.

## race gate

```
ruby -Itests tests/<name>_test.rb
```

MRI's GVL serializes bytecode, so there is no data-race instrumentation. the
race gate's job here is *logical* races: when the spec's operators are concurrent
(`merges_responses`, `tolerates_partial_failure`, `times_out_in`) the suite must
include a **stress** test (many `Thread`s) asserting an invariant no interleaving
breaks; that test green IS the race-gate evidence. a plain CLI triggers no race
gate.

## test tree

one canonical location: `tests/` inside the project — `tests/*_test.rb`. the
reviewed copy IS the run copy. `tests/intent-map.yaml` references the
`tests/*_test.rb` paths directly, and `suite.tree: tests`.

## framework

stdlib **`minitest`** (ships with Ruby) — `require "minitest/autorun"`, no
third-party gem. conventions:

- tests exercise the **CLI as a subprocess**, never by requiring the impl into
  the test process — use `Open3.capture3("ruby", "src/<name>.rb", *args,
  stdin_data: ...)` so exit status, stdout/stderr, and stdin/blocking are
  observed at the process boundary.
- each intent test is a **method** `def test_<intent_id>_<slug>` on a
  `Minitest::Test` subclass (the driver counts every `def test…`); helpers must
  NOT be named `test…`.
- services boot as a subprocess with `PORT=0` + a `LISTENING <host:port>` line on
  stdout; teardown kills the child.

## test naming

`test_<intent_id>_<slug>` — dashes in intent ids map to underscores
(`rubycli-functional-003` → `def test_rubycli_functional_003_get_missing_key`).
the intent id is the load-bearing part. snake_case `test_` is the minitest
convention the driver keys on; advisory-only tests take a
`test_advisory_<intent_id>_…` name.

## run / packaging

- the impl is `src/<name>.rb` (a `__FILE__ == $0`-guarded script) or small
  `src/*.rb` files; the CLI entry is `ruby src/<name>.rb`.
- dependency-free by default (stdlib + bundled gems only); if a runtime gem is
  unavoidable it is pinned in a committed `Gemfile`/`Gemfile.lock`. otherwise
  there is no lockfile.
- atomic writes use `Tempfile` + `File.rename` (atomic rename on the same
  filesystem), mirroring the other goldens.

## static checks

`ruby -c` is the required floor. cheap extras the build stage runs when
available, never installing them to do so: `rubocop` (lint/style). it does not
substitute for the stress test where concurrency operators fire.

## verified status

Ruby is verified: `trials/rubycli/` (cli-tool) is green under `intentpkg build`
and pinned in the regression suite (`regression/oracles.sha1`, run as
`polyglot:ruby:rubycli`).
