---
name: httpd
domain: service
maturity: draft
license: ISL
---

# httpd — a tiny HTTP key/value JSON API

a single Go binary (stdlib `net/http` only) serving a key/value store over
HTTP. the store is in-memory (a trial, not a product); no database, no
third-party dependencies — the dependency-pinning floor item is trivially
satisfied. every response — success or error — is a JSON object, never an empty
body. protected routes require a bearer token; a small set of routes exercises
concurrency (a fan-out batch read) and a per-request time budget.

## stack

- language: go
- build: go build -o httpd .
- start: ./httpd
- test: go test ./e2e/...

On start the server binds `127.0.0.1` on the port from the `PORT` env var
(empty or `"0"` selects a free port) and prints exactly one line to stdout as
its first output — `LISTENING <host:port>` — then serves. a client reads that
line to learn it is ready and where to reach it.

## config

- port_env: PORT
- token_env: HTTPD_TOKEN

`PORT` empty or `"0"` => bind `127.0.0.1` to a free port. `HTTPD_TOKEN` carries
the bearer token required on protected routes; no secret is hardcoded in source
— the token is read from the environment at startup.

## auth

- method: bearer
- protected routes require the header `Authorization: Bearer <HTTPD_TOKEN>`. a
  protected request that is missing the header, carries a non-`Bearer` scheme,
  or presents a token that does not equal `HTTPD_TOKEN` responds 401 with the
  JSON body `{"error":"unauthorized"}`. auth is checked before the handler body
  runs.

## routes

### GET /healthz
- auth: none
- responds 200 with the JSON body `{"status":"ok"}`. does no I/O and answers
  well within a short deadline.

### PUT /kv/{key}
- auth: required
- body: `{"value":"..."}`
- with a valid token, stores `value` under `{key}` and responds 200 with the
  JSON body `{"key":"<key>","value":"<value>"}`. idempotent: the same PUT
  applied twice leaves identical store state and returns 200 both times.
  without a valid token responds 401 `{"error":"unauthorized"}`.

### GET /kv/{key}
- auth: required
- with a valid token: responds 200 with `{"key":"<key>","value":"<value>"}`
  when the key is present; responds 404 when the key is absent. without a valid
  token responds 401.

### DELETE /kv/{key}
- auth: required
- destructive: true
- destructive_reversibility: irreversible
- with a valid token: permanently removes `{key}` and responds 200 with the
  JSON body `{"key":"<key>","deleted":true,"warning":"irreversible"}`. the
  removal is destructive and irreversible; the service safeguard is the
  `warning` field in the success body (no interactive prompt — a service is
  called non-interactively). a subsequent GET of that key responds 404.
  deleting a key that is absent responds 404. without a valid token responds
  401.

### POST /batch
- auth: required
- body: `{"keys":["k1","k2",...]}`
- with a valid token: reads every requested key concurrently (one goroutine per
  key) and merges the results into a single 200 response with the JSON body
  `{"results":{"<key>":"<value-or-null>"}}`. a key that is absent yields `null`
  in `results` — a partial miss is tolerated and the batch still responds 200.
  without a valid token responds 401.

### GET /slow
- auth: required
- query: `ms` — sleep this many milliseconds before responding.
- with a valid token: sleeps `ms` then responds 200. the server enforces a
  per-request budget of 1 second via `http.TimeoutHandler`; a request whose
  handling exceeds the budget responds 503 rather than hanging. without a valid
  token responds 401.

## patterns

auth middleware runs before every protected handler and rejects a missing or
invalid `Authorization: Bearer <HTTPD_TOKEN>` with 401 `{"error":"unauthorized"}`
before the handler body executes; `GET /healthz` is the only unauthenticated
route. an unknown route (any path the router does not register) responds 404.
the `/batch` handler fans the reads out across goroutines and merges them into
one response object — concurrent access to the shared store is synchronized so
the race detector stays clean. the 1-second per-request budget is applied
uniformly via `http.TimeoutHandler`; a handler that exceeds it yields 503. every
response body is a JSON object and never leaks the bearer token or internal
errors.
