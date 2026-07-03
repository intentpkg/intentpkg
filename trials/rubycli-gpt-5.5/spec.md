---
name: rbkv
domain: cli-tool
maturity: draft
license: ISL
---

# rbkv — a tiny persistent key/value store CLI

a single-script key/value store. pairs live in a JSON file (the path comes from
the `RBKV_STORE` environment variable, defaulting to `rbkv.json` in the working
directory). a key is a string and a value is a string; structured JSON goes to
stdout, human diagnostics go to stderr.

## stack

- language: ruby
- build: ruby -c src/rbkv.rb

## config

- store_env: RBKV_STORE
- store_default: rbkv.json

## output

- formats: [json, text]
- json_stream: stdout
- error_stream: stderr

## exit_codes

- success: 0
- usage_error: 2
- not_found: 4

## commands

### rbkv > version

- path: version
- output: json
- text: prints the tool name and version as a JSON object
  (`{"name":"rbkv","version":"..."}`) on stdout, exits 0.

### rbkv > set

- path: set
- args: [key, value]
- idempotent: true
- text: stores the pair (persisted to the JSON store), exits 0. setting an
  existing key overwrites its value; setting a key to the same value it already
  holds leaves identical state (idempotent). a missing `key` or `value` argument
  is a usage error (exit 2, message on stderr).

### rbkv > get

- path: get
- args: [key]
- output: text
- text: prints the value for the named key on stdout, exits 0. a key that does
  not exist is not_found (exit 4, message on stderr). a missing `key` argument is
  a usage error (exit 2).

### rbkv > del

- path: del
- args: [key]
- idempotent: false
- text: removes the named key, exits 0. a key that does not exist is not_found
  (exit 4, message on stderr). a missing `key` argument is a usage error
  (exit 2).

### rbkv > list

- path: list
- output: json
- paginated: false
- text: prints a JSON object of all pairs (`{"k":"v",...}`) on stdout, exits 0.
  an empty store prints `{}`.

### rbkv > clear

- path: clear
- destructive: true
- destructive_reversibility: irreversible
- interactive: true
- text: permanently removes ALL pairs. before clearing, it prompts
  `clear all pairs? [y/N]` on stderr and reads a line from stdin; it clears the
  store only if the reply is `y` (anything else leaves the store unchanged and
  exits 0). exits 0 either way.

## patterns

unknown commands and a bare invocation with no command are usage errors (exit 2)
with a short message on stderr. every command reads and writes the same JSON
store atomically — a crash mid-write must not corrupt the file (write to a temp
file in the same directory, then rename). the store is read on each invocation
and the full pair set is rewritten on any mutation. there is no concurrency: each
invocation is a single process touching the store once.
