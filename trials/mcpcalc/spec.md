---
name: mcpcalc
domain: mcp-server
maturity: draft
license: ISL
---

# mcpcalc — a minimal MCP server

a single Go binary (stdlib only) that speaks the Model Context Protocol as a
JSON-RPC 2.0 endpoint over stdio. it reads newline-delimited JSON-RPC request
objects from stdin and writes one newline-delimited JSON-RPC response object to
stdout per request. it exposes two trivial tools — `add` and `echo` — and the
protocol methods an agent needs to discover and call them. there is no upstream
API, no credentials, and no external state: every tool is a pure function of its
arguments.

## stack

- language: go
- build: go build -o mcpcalc .

## transport

- type: stdio

requests and responses are newline-delimited JSON objects: one JSON-RPC request
object per input line, one JSON-RPC response object per output line. the server
does not batch and does not emit notifications.

## tools

every tool is listed by `tools/list` with a `name`, a `description`, and an
`inputSchema` (a JSON Schema object). a `tools/call` result is the MCP content
shape: `{"content":[{"type":"text","text":"<value>"}]}`. arguments are validated
against the tool's required fields **before** the tool executes; a call missing a
required field is rejected with an error response, not a partial result.

### add

- name: add
- description: returns the sum of two numbers
- input:
  - a: { type: number, required: true }
  - b: { type: number, required: true }
- output: a content array carrying one text item whose text is the sum `a + b`
- text: `tools/call` with `name:"add"` and `arguments:{"a":<number>,"b":<number>}`
  responds with a result `{"content":[{"type":"text","text":"<a+b>"}]}`. a call
  missing `a` or `b` is rejected before execution with an error response whose
  message names the missing field. the example valid input is
  `{"a":2,"b":3}` (result text `"5"`).

### echo

- name: echo
- description: returns the text it was given
- input:
  - text: { type: string, required: true }
- output: a content array carrying one text item equal to the input `text`
- text: `tools/call` with `name:"echo"` and `arguments:{"text":<string>}`
  responds with a result `{"content":[{"type":"text","text":"<text>"}]}`. a call
  missing `text` is rejected before execution with an error response whose
  message names the missing field. the example valid input is
  `{"text":"hello"}` (result text `"hello"`).

## config

- secrets: none — the server wraps no API and loads no credentials. no
  environment variables, no config files, no secret manager.

## patterns

the server reads stdin line by line; for each line it parses a JSON-RPC 2.0
request and dispatches on `method`, echoing the request `id` on every response.

- `initialize` responds with a result
  `{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"mcpcalc","version":"0.1.0"}}` —
  carrying `protocolVersion`, `capabilities`, and `serverInfo`.
- `tools/list` responds with a result `{"tools":[...]}` containing both `add`
  and `echo`, each with its `name`, `description`, and `inputSchema`.
- `tools/call` dispatches on the `name` argument to the named tool (above). an
  unknown tool name, or a call missing a required argument, is an error response;
  validation runs before any tool executes.
- `ping` responds with an empty result `{}`, echoing the request `id` — the
  liveness check agents use.
- an **unknown method** responds with a JSON-RPC error whose `code` is `-32601`
  (method not found), never a crash and never a success result.
- a request that is **not valid JSON-RPC** — unparseable JSON, or a JSON value
  that is not a well-formed request object — responds with a JSON-RPC error whose
  `code` is `-32600` (invalid request). a malformed line must not crash the
  process, hang it, or close the connection: the server logs nothing to the wire
  beyond the error response and continues reading the next line.
- **internal failures** collapse to a JSON-RPC error whose `code` is `-32603`
  (internal error) with a generic message. stack traces, file paths, and other
  implementation detail never cross the wire — they belong in server-side logs
  (stderr) only. this is the error-envelope floor item: the server never leaks
  internals to the remote caller.
- on **EOF on stdin** the server stops reading and exits cleanly with status
  code `0`. no panic, no non-zero exit on a clean end of input.

all output is written to stdout; any human/diagnostic logging is confined to
stderr and is never part of the JSON-RPC wire contract.

## extraction-notes

forward-build trial — this spec is authored from a brief, not extracted from an
existing repo, so the extraction-fidelity round-trip is not applicable; the
build-to-green is the behavioral evidence (see the ledger `fidelity` block).

- **transport.** stdio only; no SSE. the stdio structural and protocol rules
  apply as written; no SSE behavior is in scope.
- **resources / prompts.** none exposed. the `resources` and `prompts` rule
  families do not fire — recorded as non-firing, not invented as empty sections.
- **no upstream API, no auth, no credentials.** the no-hardcoded-secrets floor
  item is trivially satisfied (no `## api`, no secrets in `## config`); the
  authentication/access-control floor item is not-applicable — there is no
  state-modifying tool and no sensitive operation to gate (both tools are pure
  functions of their arguments).
- **no destructive tools.** neither `add` nor `echo` mutates external state, so
  the destructive-annotation floor item and the server-side-gate hardening rule
  are not-applicable; no `tools.*.destructive` field is present.
- **error envelope.** internal errors collapse to `-32603` with a generic
  message and stack traces stay server-side — the error-envelope floor item is
  addressed in `## patterns` and in the dedicated intent.
- **dependency pinning.** stdlib only; `go.mod` is committed and declares no
  third-party dependencies, so there is no `go.sum` to pin and the
  dependency-pinning floor item is trivially satisfied.
- **wire-shape error codes are interpretation-dependent.** the closed operator
  set has no operator for a JSON-RPC error `code` value (the cli-tool
  `exits_with` and service `responds_with` operators do not model a wire error
  envelope), so the missing-argument, ping, unknown-method, and invalid-request
  intents fall back to prose interpretation and are marked
  `interpretation_dependent: true` in the ledger. the JSON shape of a result
  (the `produces(json)` operator) is still asserted where it applies.
