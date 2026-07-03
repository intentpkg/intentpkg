---
name: rkvd
domain: service
maturity: draft
license: ISL
---

# rkvd — a tiny HTTP key/value service

a single-binary key/value service over HTTP, hand-rolled on `std::net` with no
web framework and no third-party crates. the store is an in-memory map of string
keys to string values, shared across connections behind a `Mutex`. every value
is a request body; there is no on-disk persistence (the process is the store).
structured results go back as JSON object bodies; the body of a `GET` hit is the
stored value verbatim.

## stack

- language: rust
- build: cargo build --quiet

## config

- port_env: PORT
- port_default: 0
- token_env: RKVD_TOKEN
- readiness_line: "LISTENING 127.0.0.1:<port>"

the server reads `PORT` from the environment at startup; `PORT=0` means the OS
picks a free port. once the listener is bound the server prints exactly one line
`LISTENING 127.0.0.1:<port>` to stdout and then serves. the bearer token is read
from `RKVD_TOKEN` at startup and is never hardcoded in source nor echoed in any
response body.

## output

- formats: [json, text]
- json_body: structured responses (errors, batch results, delete acks)
- value_body: the raw stored value on a GET hit

## auth

- scheme: bearer
- header: Authorization: Bearer <token>
- text: every request must carry `Authorization: Bearer <token>` matching
  `RKVD_TOKEN`. a missing header, a non-`Bearer` scheme, or a wrong token is
  unauthorized: HTTP 401 with the JSON body `{"error":"unauthorized"}`. the
  token is never reflected in any response.

## status_codes

- ok: 200
- created: 201
- unauthorized: 401
- not_found: 404

## routes

### rkvd > GET /kv/{key}

- method: GET
- path: /kv/{key}
- output: value
- text: returns 200 with the stored value as the body when the key is present;
  404 when the key is absent. an unauthenticated request is 401.

### rkvd > PUT /kv/{key}

- method: PUT
- path: /kv/{key}
- output: json
- idempotent: true
- text: stores the request body as the value for `key`. returns 201 when the key
  did not previously exist (a create) and 200 when it replaced an existing value
  (an update); the body is the JSON object `{"key":...,"value":...,"created":...}`.
  applying the same PUT twice leaves identical store state (idempotent). an
  unauthenticated request is 401.

### rkvd > DELETE /kv/{key}

- method: DELETE
- path: /kv/{key}
- output: json
- destructive: true
- destructive_reversibility: irreversible
- text: removes `key` from the store. returns 200 with the JSON object
  `{"key":...,"deleted":true,"warning":"irreversible"}` when the key was present;
  404 when it was absent. there is no recovery — the removal is the safeguard's
  declared `warning:"irreversible"` body field, not a prompt (a service has no
  interactive stdin). an unauthenticated request is 401.

### rkvd > POST /batch

- method: POST
- path: /batch
- output: json
- text: the body is a JSON object `{"ops":[ ... ]}` listing N operations, each
  `{"op":"get|put|delete","key":...,"value":...}`. an op may carry an optional
  `"sleep_ms"` (a test/load hook: the worker sleeps that long before applying its
  op, used to drive the timeout path). the server applies the ops CONCURRENTLY —
  one worker thread per op, all sharing the single `Mutex`-guarded store — and
  MERGES the per-op outcomes into one response object `{"results":[ ... ]}`,
  results in request order. a single bad op (an unknown `op`, a missing `key`)
  does not fail the batch: its slot carries an error object `{"error":...}` while
  the others still apply (tolerates partial failure). the whole batch is bounded
  by a per-batch TIMEOUT (1s); if a worker does not finish within the budget the
  response is still produced — the unfinished slot carries the timeout
  placeholder `{"error":"timeout"}` — rather than hanging. an unauthenticated
  request is 401.

## patterns

every response body is either a JSON object (errors, PUT/DELETE/POST acks) or a
raw value (a GET hit). the shared store is a single `Mutex<HashMap<String,
String>>`; the `/batch` fan-out spawns one thread per op and all threads contend
on that one lock, so a concurrent batch must never lose an update, never panic,
and never observe a torn write. an unknown route or method is 404. the readiness
contract is strict: the very first stdout line is `LISTENING 127.0.0.1:<port>`,
emitted only after the socket is bound, so a client can connect without sleeping.
