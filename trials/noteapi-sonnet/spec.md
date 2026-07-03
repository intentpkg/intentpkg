---
name: noteapi
domain: service
primitives: [base, routes, auth, health]
maturity: draft
license: ISL
description: a tiny HTTP notes service with bearer auth, registration, and a health endpoint
---

# noteapi

a minimal HTTP service: register a user, log in for a bearer token, and
create/list notes behind auth. it is the service-domain green trial — chosen to
verify the one L4 operator the cli-tool trials (kv, multi) could not exercise:
`responds_with(status)`, across the full status range a real service returns
(200 / 400 / 401 / 409 / 422), plus `requires_auth`, `produces(json)`, and
`times_out_in` on health.

state is in-memory (a trial, not a product); no database, no third-party
dependencies — the dependency-pinning floor item is trivially satisfied.

## stack

- language: go
- build: go build -o noteapi .
- start: ./noteapi
- test: go test ./e2e/...

On start the server binds 127.0.0.1 on the port from the `PORT` env var (or a
free port if unset) and prints `LISTENING <host:port>` as its first stdout line
so a client knows it is ready and where to reach it.

## auth

- method: bearer
- a token is obtained from `POST /login` with valid credentials and sent as
  `Authorization: Bearer <token>` on protected routes.

## routes

### GET /health
- auth: none
- responds 200 with a JSON body `{"status":"ok"}`. must answer well within a
  short deadline (it does no I/O).

### POST /register
- auth: none
- body: `{"username","password"}` (both required)
- creates a user and responds 201 **with a JSON object body** (e.g.
  `{"username":"<name>"}`); every response from this service — success or error
  — is a JSON object, never an empty body. a missing/empty field responds 400. a
  username that already exists responds 409 (duplicate), without revealing
  details of the existing record. registering the same username twice does not
  create a second user.

### POST /login
- auth: none
- body: `{"username","password"}`
- valid credentials respond 200 with `{"token"}`. invalid credentials (unknown
  user or wrong password) respond 401. a missing/empty field responds 400.

### GET /notes
- auth: required
- without a valid bearer token responds 401. with a valid token responds 200
  with a JSON array of the caller's notes.

### POST /notes
- auth: required
- body: `{"text"}` (required, non-empty)
- without a valid bearer token responds 401. with a valid token and a non-empty
  text, creates a note and responds 201 with `{"id","text"}`. an empty/missing
  text responds 422.

## patterns

handlers parse and validate the JSON body before any state change. auth
middleware runs before the protected handlers and rejects missing/invalid
tokens with 401 before the handler body executes. an unknown route responds
404. errors are returned as a JSON object `{"error"}` and never leak the bearer
token or stored passwords.
