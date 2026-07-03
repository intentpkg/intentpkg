---
name: kv-extracted
domain: cli-tool
maturity: draft
license: ISL
---

# kv-extracted — a tiny local key-value store CLI

a single-binary key-value store. entries live in a JSON object file whose path
is resolved as: the `--store <path>` flag (or `--store=<path>`) if given, else
the `KV_STORE` environment variable if set and non-empty, else `kv-store.json`
in the working directory. structured JSON (`version`, `list`) goes to stdout;
the looked-up value (`get`) goes to stdout; all usage messages, diagnostics,
the delete confirmation prompt, and "aborted" go to stderr. the version string
is `0.1.0`.

## stack

- language: go
- build: go build -o kv-extracted .

## config

- store_flag: --store
- store_env: KV_STORE
- store_default: kv-store.json

a missing store file is treated as an empty store, not an error. an empty
(zero-byte) store file is likewise an empty store. the store file is a flat
JSON object mapping string keys to string values.

## output

- formats: [json, text]
- json_stream: stdout
- value_stream: stdout
- error_stream: stderr

## exit_codes

- success: 0
- aborted: 1
- usage_error: 2
- not_found: 4

note: there is no exit code 3, and the unknown-command / no-command cases use
exit 2 (usage), not exit 1. store load/save failures map to exit 4. see
`## extraction-notes`.

## commands

all commands accept the global `--store <path>` / `--store=<path>` flag, which
is stripped from the argument list before the command's own positional
arguments are read (so `kv set --store x.json k v` and `kv set k v --store
x.json` are equivalent).

### kv > version

- path: version
- output: json
- text: prints a JSON object `{"name":"kv","version":"0.1.0"}` on stdout and
  exits 0. takes no arguments (extra arguments are ignored).

### kv > set

- path: set
- args: [key, value]
- text: stores `value` under `key` in the store and exits 0. fewer than two
  positional arguments is a usage error: prints `kv set: usage: kv set <key>
  <value>` on stderr and exits 2. if the store cannot be loaded or saved,
  prints `kv set: <error>` on stderr and exits 4. setting an existing key
  overwrites its value.

### kv > get

- path: get
- args: [key]
- output: text
- text: prints the value stored under `key` on stdout (one line) and exits 0.
  no positional argument is a usage error: prints `kv get: usage: kv get
  <key>` on stderr and exits 2. a key that is not present is not_found: prints
  `kv get: key not found: <key>` on stderr and exits 4. if the store cannot be
  loaded, prints `kv get: <error>` on stderr and exits 4.

### kv > list

- path: list
- output: json
- paginated: false
- text: prints the entire store as a JSON object (`key:value` pairs) on stdout
  and exits 0. an empty or missing store prints `{}`. if the store cannot be
  loaded, prints `kv list: <error>` on stderr and exits 4. takes no arguments.

### kv > delete

- path: delete
- args: [key]
- flags: [--yes]
- destructive: true
- destructive_reversibility: irreversible
- interactive: true
- text: removes `key` from the store and exits 0. unless `--yes` is given, it
  first prompts `delete "<key>"? [y/N] ` on stderr and reads one line from
  stdin; it proceeds only if the trimmed, lower-cased reply is `y` or `yes`,
  otherwise it prints `aborted` on stderr and exits 1 without modifying the
  store. `--yes` skips the prompt entirely. no positional argument (after
  `--yes` is stripped) is a usage error: prints `kv delete: usage: kv delete
  [--yes] <key>` on stderr and exits 2. a key that is not present is not_found:
  prints `kv delete: key not found: <key>` on stderr and exits 4. if the store
  cannot be loaded or saved, prints `kv delete: <error>` on stderr and exits 4.

## patterns

a bare invocation with no command prints `kv: a command is required
(version|set|get|list|delete)` on stderr and exits 2. an unknown command
prints `kv: unknown command "<cmd>"` on stderr and exits 2 — note this is the
usage code (2), not a dedicated unknown-command code (1).

every mutating command (`set`, `delete`) writes the store atomically: the new
JSON is written to a temporary file (`.kv-*.tmp`) in the same directory as the
store and then renamed over the target, so a crash mid-write cannot corrupt or
truncate the existing store.

output streams are split: machine output (the `version` and `list` JSON, the
`get` value) is written to stdout, while every diagnostic — usage messages,
not-found / load / save errors, the delete prompt, and `aborted` — is written
to stderr. this split is load-bearing for pipe consumers.

the store is a local on-disk file; there is no network, no API, no
authentication, and no credentials anywhere in the tool.

## extraction-notes

durable residue and uncertainties from reading `main.go` and `store.go`:

- **non-standard exit-code mapping (deviation).** the cli-tool rule set binds
  exit 1 to unknown-command, exit 2 to api/network error, exit 3 to auth
  failure. kv does none of these: it uses 0=success, 1=aborted-confirmation,
  2=usage (covering both the no-command and unknown-command cases), 4=not_found
  / store-load-or-save failure. there is no exit 3 and no auth path, so the
  exit-3 / api-error rules do not fire. the unknown-command rule (which expects
  exit 1) fires with the spec's actual value substituted (exit 2), per the
  "operator values follow the spec" policy.

- **store load/save errors share the not_found code (4).** `set`, `get`,
  `list`, and `delete` all map a `loadStore`/`saveStore` error to exit 4, the
  same code used for a genuinely-missing key. the code does not distinguish an
  I/O / parse failure from a missing key at the exit-code level. recorded as
  observed; not separately tested as its own intent here.

- **`--store` flag parsing.** `extractValueFlag` removes the first `--store
  <value>` or `--store=<value>` occurrence (and consumes the following token in
  the spaced form) from anywhere in the argument list before positional args
  are read. a `--store` with no following token, or an empty value, falls
  through to `KV_STORE` then the default. there is no `--help` handling and no
  `version` flag — `version` is only a subcommand.

- **`--yes` placement.** for `delete`, `extractBoolFlag` removes `--yes` from
  anywhere in the args before the positional key is read, so `kv delete --yes
  k` and `kv delete k --yes` are equivalent.

- **confirmation reply set.** the delete prompt accepts `y` or `yes`
  (case-insensitive, whitespace-trimmed) as consent; every other reply
  (including EOF / empty line) aborts with exit 1. there is no automation
  `--dry-run`; `--yes` is the only non-interactive bypass.

- **no input validation beyond arity.** keys and values are arbitrary strings;
  there is no length, character, or format validation. an empty-string key or
  value is accepted (`kv set "" ""` succeeds). the destructive op is
  irreversible (no `.bak`, no recovery path in the code).

- **extra positional arguments are ignored.** `version` and `list` ignore any
  trailing args; `get`/`set`/`delete` use only the first one/two positionals
  and ignore the rest. no command errors on surplus arguments.

- **dependency pinning.** the module uses only the Go standard library
  (`bufio`, `encoding/json`, `fmt`, `os`, `strings`, `path/filepath`); `go.mod`
  declares `go 1.26` with no external dependencies, so there is no `go.sum` and
  the dependency-pinning floor item is trivially satisfied (no third-party
  surface to pin).

- **considered-but-non-firing rule groups.** no `## api` (no auth, no exit-3,
  no sandbox, no HTTP wiring), no agent envelope, no multi-project config, no
  user-facing pagination flag — all recorded as non-firing in the ledger.

- **store file permissions (uncertainty / hardening gap).** the atomic write
  uses `os.CreateTemp` + `os.Rename`; the resulting store file therefore gets
  the OS default temp-file mode (0600 on typical POSIX systems via CreateTemp),
  but the code never explicitly chmods it and never creates a directory, so a
  store written into an existing world-readable directory inherits that
  directory's exposure. the store holds plain key/value data, not declared
  secrets, so this is noted as a hardening observation, not a floor failure.
