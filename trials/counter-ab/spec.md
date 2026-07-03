---
name: counter
domain: service
primitives: [base, routes, auth, health]
maturity: draft
license: ISL
description: a tiny HTTP per-user counter service with bearer auth
---

# counter

a minimal HTTP service: register a user, log in for a bearer token, and
increment / read a private integer counter behind auth. it is the LLM-A/LLM-B
trial — the spec and its frozen test suite are authored by one model (the test
author); a second model writes the code to pass those visible tests and iterates
to green. state is in-memory; standard library only, no third-party deps.

## stack

- language: go
- build: go build -o counter .
- start: ./counter
- test: go test ./e2e/...

On start the server binds 127.0.0.1 on the port from the `PORT` env var (or a
free port if `PORT` is unset or `0`), and prints `LISTENING <host:port>` as its
**first stdout line** so a client knows it is ready and where to reach it. To
avoid a port race, the server must bind the listener **once** and serve on that
same bound listener — it must not probe a port, release it, and re-bind.

## auth

- method: bearer
- a token is obtained from `POST /login` with valid credentials and sent as
  `Authorization: Bearer <token>` on protected routes.

## routes

### GET /health
- auth: none
- responds 200 with a JSON object body `{"status":"ok"}`.

### POST /register
- auth: none
- body: `{"username","password"}` (both required, non-empty)
- creates a user and responds 201 with a JSON object body `{"username":"<name>"}`.
  a missing/empty field responds 400. a username that already exists responds 409,
  without revealing details of the existing record. registering the same username
  twice does not create a second user.

### POST /login
- auth: none
- body: `{"username","password"}`
- valid credentials respond 200 with `{"token":"<token>"}`. invalid credentials
  (unknown user or wrong password) respond 401. a missing/empty field responds 400.

### GET /counter
- auth: required
- without a valid bearer token responds 401. with a valid token responds 200 with
  `{"value":<n>}` — the caller's current counter (0 for a never-incremented user).

### POST /counter/increment
- auth: required
- body: optional `{"by":<int>}`. if `by` is omitted, the increment is 1. `by`
  must be a positive integer; a `by` <= 0 (or non-integer) responds 422.
- without a valid bearer token responds 401. with a valid token, atomically adds
  `by` to the caller's counter and responds 200 with `{"value":<new total>}`.

## patterns

every response — success or error — is a JSON object, never an empty body;
errors are `{"error":"<message>"}` and never leak the bearer token or stored
passwords. auth middleware runs before the protected handlers and rejects
missing/invalid tokens with 401 before the handler body executes. an unknown
route responds 404. each user's counter is private — a token only reads and
mutates its own counter. increments may arrive concurrently, so counter updates
must be race-free (guard shared state).
