---
name: kv
domain: cli-tool
primitives: [commands, config, output, destructive, interactive]
maturity: draft
license: ISL
description: a tiny local key-value store CLI persisting to a JSON file
---

# kv

a minimal local key-value store on the command line. it persists string
key/value pairs to a JSON file and exposes set / get / list / delete / version.
no network, no auth — a deliberately small but real surface chosen as the
green end-to-end trial for the v8 pipeline.

## stack

- language: go
- build: go build -o kv .
- test: go test ./e2e/...

## config

- store_path: the JSON file the store lives in. resolved as: the `--store`
  flag, else the `KV_STORE` environment variable, else `./kv-store.json`.
- format: the on-disk format is a single JSON object mapping string keys to
  string values. a missing store file is treated as an empty store, not an
  error.

## output

- formats: json
- default_pipe: json
- machine output (the JSON object, a value, the version object) is written to
  stdout; human diagnostics (errors, the delete confirmation prompt) are
  written to stderr. structured output never goes to stderr and diagnostics
  never go to stdout.

## exit_codes

- 0: success
- 2: usage error (missing required argument, unknown command, unknown flag)
- 4: not found (get/delete on a key that does not exist)
- 1: aborted (a destructive operation the user declined at the prompt)

## commands

### root > version
- args: none
- prints a JSON object `{"name":"kv","version":"<v>"}` to stdout and exits 0.

### root > set
- args: key, value (both required)
- stores value under key, persisting to the store file, and exits 0. setting an
  existing key overwrites it. running the same `set` twice with identical
  arguments leaves the store in an identical state (idempotent).

### root > get
- args: key (required)
- prints the stored value (followed by a newline) to stdout and exits 0. if the
  key does not exist, writes an error to stderr and exits 4.

### root > list
- args: none
- prints the entire store as a JSON object to stdout and exits 0. an empty store
  prints `{}`. output is valid JSON on stdout.

### root > delete
- args: key (required)
- flags: --yes (skip the confirmation prompt)
- destructive: true
- irreversible: true
- interactive: true
- removes key from the store. unless `--yes` is given, it first writes a
  confirmation prompt to stderr and reads a line from stdin; it proceeds only on
  `y`/`yes` and otherwise aborts without modifying the store and exits 1. with
  `--yes` it deletes without prompting and exits 0. deleting a key that does not
  exist exits 4 (after any confirmation).

## patterns

the store is loaded fresh on each invocation and written back atomically (write
to a temp file in the same directory, then rename) so a crash mid-write cannot
corrupt it. all five subcommands require the store path to be resolvable; only
`delete` reads stdin, and only when `--yes` is absent.
