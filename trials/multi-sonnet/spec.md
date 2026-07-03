---
name: multi
domain: cli-tool
primitives: [commands, config, output, api]
maturity: draft
license: ISL
description: a CLI that fans out to several upstream API endpoints in parallel and merges the results
---

# multi

a small CLI that wraps an HTTP API and, for one logical resource, **fans out to
several upstream endpoints concurrently** and merges their results into a single
response. it is the harder green trial: chosen specifically to exercise the L4
operators the earlier kv trial could not — `requires_auth`, `merges_responses`,
`tolerates_partial_failure`, and `times_out_in` — against a real fake upstream.

parallel fan-out is behavioral, not a primitive: it lives in `## patterns` prose
and surfaces as the `merges_responses` / `tolerates_partial_failure` operators
(per the extract-spec primitive-vocabulary discipline).

## stack

- language: go
- build: go build -o multi .
- test: go test ./e2e/...

## api

- base_url: resolved as the `--base` flag, else the `MULTI_BASE_URL` env var. a
  missing base_url on a command that needs it is a usage error.
- auth: bearer. the token is resolved as the `--token` flag, else the
  `MULTI_TOKEN` env var. every upstream request carries `Authorization: Bearer
  <token>`.

## config

- timeout: the per-operation deadline, as the `--timeout` flag (a Go duration,
  e.g. `200ms`, `5s`), default `5s`.

flags (`--base`, `--token`, `--timeout`) may appear **anywhere on the command
line, including after the subcommand and its positional arguments** — e.g.
`multi inspect --timeout 200ms <id>` and `multi inspect <id> --timeout 200ms`
are both valid. an unrecognized flag is a usage error.

## output

- formats: json
- default_pipe: json
- machine output (the merged JSON object, the version object) goes to stdout;
  diagnostics (errors) go to stderr. the bearer token is never written to either
  stream.

## exit_codes

- 0: success
- 1: operation error (an upstream timeout — the operation did not complete in time)
- 2: usage error (missing required argument, missing base_url, unknown command)
- 3: authentication failure (no token provided, or an upstream 401)

## commands

### root > version
- args: none
- prints `{"name":"multi","version":"<v>"}` to stdout and exits 0.

### root > inspect
- args: id (required)
- requires authentication (bearer). with no token it exits 3 before any request.
- fans out to three upstream endpoints — `/a/{id}`, `/b/{id}`, `/c/{id}` — **in
  parallel**, each with the bearer token and the operation timeout, and merges
  their JSON bodies into one object `{"a":…,"b":…,"c":…}` on stdout, exit 0.
- if an upstream returns 401, the operation fails authentication and exits 3.
- if an upstream returns a server error (5xx) or is otherwise unreachable while
  still responding within the deadline, its slot in the merged object is filled
  with `null` (a placeholder) and the operation still succeeds (exit 0) — partial
  failure is tolerated, not fatal.
- if any upstream does not respond within the timeout, the whole operation fails
  with a timeout error on stderr and exits 1 — it must not hang.

## patterns

the three sub-requests are issued concurrently (goroutines sharing one
`context.WithTimeout`), not sequentially, so total latency is bounded by the
slowest single endpoint rather than their sum. a 5xx is a *response* (tolerated,
→ null); a deadline with no response is a *timeout* (fatal, → exit 1). these are
deliberately different: `tolerates_partial_failure` covers the former,
`times_out_in` the latter.
