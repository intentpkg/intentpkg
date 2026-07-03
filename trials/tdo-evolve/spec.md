---
name: tdo
domain: cli-tool
maturity: draft
license: ISL
---

# tdo — a tiny task list CLI

a single-binary task list. tasks live in a JSON file (the path comes from the
`TDO_FILE` environment variable, defaulting to `tdo.json` in the working
directory). each task has an integer `id` (assigned in increasing order, never
reused), a `text` string, and a `done` boolean. structured JSON goes to stdout;
human diagnostics go to stderr.

## stack

- language: go
- build: go build -o tdo .

## config

- store_env: TDO_FILE
- store_default: tdo.json

## output

- formats: [json, text]
- json_stream: stdout
- error_stream: stderr

## exit_codes

- success: 0
- usage_error: 2
- not_found: 4

## commands

### tdo > version

- path: version
- output: json
- text: prints the tool name and version as a JSON object on stdout, exits 0.

### tdo > add

- path: add
- args: [text]
- text: appends a new task with the next id and `done:false`, prints the new
  id on stdout, exits 0. a missing `text` argument is a usage error (exit 2,
  message on stderr).

### tdo > list

- path: list
- output: json
- paginated: false
- text: prints a JSON array of all tasks (id, text, done) on stdout, exits 0.
  an empty store prints `[]`.

### tdo > count

- path: count
- output: json
- text: prints the number of tasks as a JSON object `{"count":N}` on stdout,
  exits 0. an empty store prints `{"count":0}`.

### tdo > done

- path: done
- args: [id]
- idempotent: true
- text: sets the named task's `done` to true and exits 0. running it twice on
  the same id leaves identical state (idempotent). an id that does not exist is
  not_found (exit 4, message on stderr). a missing or non-integer id argument is
  a usage error (exit 2).

### tdo > rm

- path: rm
- args: [id]
- destructive: true
- destructive_reversibility: irreversible
- interactive: true
- text: permanently removes the named task. before removing, it prompts
  `remove task <id>? [y/N]` and reads a line from stdin; it removes the task
  only if the reply is `y` (anything else leaves the store unchanged and exits
  0). an id that does not exist is not_found (exit 4). a missing or non-integer
  id is a usage error (exit 2).

## patterns

unknown commands and a bare invocation with no command are usage errors (exit
2) with a short message on stderr. every command reads and writes the same JSON
store atomically — a crash mid-write must not corrupt the file (write to a temp
file in the same directory, then rename). ids are monotonic: removing a task
does not renumber the others, and a later `add` uses the next id above the
highest ever assigned, recorded so reuse never happens.
