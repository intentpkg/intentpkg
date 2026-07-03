# service

derivation corpus for the backend-service domain: a long-running process that
binds a port and serves HTTP, with routes, persistence, and auth. shared
policies, the security-floor preamble, the anti-injection statement, and the
bundle inclusion model live in `common.md` (their enforcing rule blocks stay
here); operator semantics, always-emit rules,
test-scaffold patterns, synthesized-placeholder conventions, and the
dynamic-gate escalation matrix live in `operators.md`. the trial-derived
deviation catalogs are under `## extraction`.

## floor

version: 1 — frozen 2026-06-12. shared preamble (the frozen-baseline +
evaluator-supplement model and the raises-a-baseline-not-an-audit framing):
`common.md`. the items are shared in shape with `cli-tool` and `mcp-server`,
applied here to the HTTP-service context.

### items

- **authentication.** sensitive operations require authentication.
  *applies to:* any route that modifies data or accesses user-specific resources.
  *what the evaluator looks for:* an `## auth` section declaring `auth.method`,
  routes marked `auth: required` for data-mutating endpoints, and middleware
  ordering in `## patterns` prose that runs auth before the handler.
- **input validation.** user-provided input is validated before processing.
  *applies to:* all POST/PUT/PATCH routes, all query parameters.
  *what the evaluator looks for:* `routes.*.method=POST|PUT|PATCH` rules
  firing (they produce body-validation intents), and fields/prose describing
  schema validation before business logic.
- **secrets management.** secrets are not hardcoded in source code.
  *applies to:* the entire codebase — no API keys, JWT secrets, DB passwords,
  or webhook secrets in source.
  *what the evaluator looks for:* a `## config` section pointing secrets at
  environment variables or a secret manager.
- **destructive safeguards.** irreversible operations have confirmation
  safeguards. *applies to:* any route marked `destructive: true`, any data
  deletion endpoint. *what the evaluator looks for:* destructive routes
  documented as such, with idempotency notes for webhook-driven destructive
  paths (a service does not need interactive confirmation — the v7 rule
  scopes that to interactive clients only).
- **injection resistance.** user input is not interpolated into queries or commands.
  *applies to:* all database queries, all shell commands, all template
  rendering. *what the evaluator looks for:* prose or patterns establishing
  parameterized queries, ORM use, or escape libraries; routes that take user
  paths/SQL fragments without explicit sanitization are a flag.
- **dependency pinning.** dependencies are pinned to exact versions and
  installed deterministically. *applies to:* all package managers
  (npm/pip/cargo/bundler/go-modules) — lockfiles committed, deterministic
  install commands used. *what the evaluator looks for:* a committed lockfile
  alongside `## stack` and a build/install step that respects it; this is
  evaluator-only (no derivation rule fires) — record from the source repo.

### considered threat categories

verdict mechanics (`considered_threats`: `addressed` / `declared_na` / `gap`,
one row per category, unfilled rows are the signal) per `common.md`; this is
the service consider-and-declare set.

- authentication & access control (per-route, data-mutating endpoints)
- authorization / IDOR / multi-tenant isolation (object-level access checks)
- input validation & schema enforcement (body, query, path params)
- secrets management (env / secret-manager; none in source)
- injection resistance (SQL / NoSQL / template / command)
- SSRF & outbound request host-pinning (URLs derived from user input)
- destructive-operation safeguards (idempotency for webhook-driven deletes)
- rate limiting / DoS (unbounded pagination, expensive endpoints)
- webhook / callback signature verification
- CORS / CSRF posture for state-changing routes
- deserialization safety (untrusted payloads)
- dependency / supply-chain (pinned + lockfile + deterministic install)
- error-response leakage (no stack traces / internals to clients)

### non-negotiable

floor-miss handling (`not_ready`, stage stops) and the baseline-not-audit
framing: `common.md`. an `## auth`-less spec with data-mutating routes will
be flagged here even if the domain schema is otherwise satisfied.

## rules

inclusion triggers below are firing conditions evaluated against the spec; the
bundle inclusion model is `common.md`'s. sections carrying no derivation
rules: `## external`, `## deployment`, `## config`, `## testing_infrastructure`,
`## patterns` — context only (config feeds the no-secrets floor check;
testing_infrastructure feeds test setup; patterns feeds test and code
generation).

### base

inclusion: always

the first two blocks are the service enforcing blocks for `common.md`'s
shared policies (the project must build; no placeholder code).

```yaml
- fields: ["stack.build"]
  category: structural
  intent: >
    the project must compile without errors using the declared build
    command — all dependencies resolve.
  mechanical:
    - name: "project builds"
      command: "{stack.build}"
      expect: { exit_code: 0 }

- fields: ["stack"]
  category: structural
  intent: >
    no placeholder code — every handler, middleware, and data access
    function fully implemented.
  mechanical:
    - name: "no placeholder code"
      file_scan:
        patterns: ["*.go", "*.ts", "*.py", "*.rb"]
        forbidden: ["// TODO", "FIXME", "not implemented"]
        exclude: ["vendor/*", "node_modules/*"]

- fields: ["routes", "stack"]
  category: structural
  intent: >
    the server must start and accept a TCP connection on the declared
    port within a reasonable time.
  mechanical:
    - name: "server starts and listens"
      service:
        start: "{stack.start}"
        ready_check: { strategy: "tcp", port: "{port}", timeout: 10 }
      expect: { started: true }

- fields: ["routes.*"]
  for_each: route
  category: performance
  tier: advisory
  intent: >
    {route.method} {route.path} should respond within a reasonable time
    under normal load — measure and report.
  mechanical:
    - name: "{route.method} {route.path} response time"
      http: { method: "{route.method}", url: "http://localhost:{port}{route.path}" }
      measure: { response_time_ms: true }
      report: true

- fields: ["routes", "health.endpoint"]
  category: performance
  tier: advisory
  intent: >
    the server should handle concurrent connections under moderate load
    without dropping requests or degrading significantly.
  mechanical:
    - name: "concurrent connection handling"
      measure: "wrk -t2 -c50 -d5s http://localhost:{port}{health.endpoint}"
      report: true
```

- `## routes` is required at the spec level, so the server-starts rule's
  `routes` binding is effectively always present.
- `{port}` is a synthesized placeholder — conventions per `operators.md`.
- performance intents are measurement-only by design (scaffolded as
  log-and-report). a spec may promote them by declaring
  `max_response_time_ms` / `min_throughput` threshold fields — an extension;
  no rule fires on them here yet.

### routes

inclusion: spec has `## routes`

```yaml
- fields: ["routes.*"]
  for_each: route
  category: functional
  intent: >
    {route.method} {route.path} must be a registered route that responds
    to requests — never 404.
  operators:
    - responds_with: not_404
  mechanical:
    - name: "{route.method} {route.path} responds"
      http:
        method: "{route.method}"
        url: "http://localhost:{port}{route.path}"
      expect: { status_not: 404 }

- fields: ["routes.*.auth=required", "auth.method"]
  for_each: route
  category: functional
  intent: >
    {route.method} {route.path} must reject unauthenticated requests with
    401/403 and a machine-readable error code; valid {auth.method}
    credentials grant access, expired credentials are rejected.
  operators:
    - requires_auth: "{auth.method}"
    - responds_with: [401, 403]
  mechanical:
    - name: "{route.method} {route.path} rejects unauthenticated"
      http: { method: "{route.method}", url: "http://localhost:{port}{route.path}" }
      expect: { status: [401, 403] }
    - name: "{route.method} {route.path} accepts valid auth"
      http:
        method: "{route.method}"
        url: "http://localhost:{port}{route.path}"
        headers: { Authorization: "Bearer {valid_test_token}" }
      expect: { status_not: [401, 403] }

- fields: ["routes.*.method=POST"]
  for_each: route
  category: functional
  intent: >
    POST {route.path} must validate the request body before processing —
    empty or malformed bodies rejected with 400/422 naming the missing or
    invalid fields.
  operators:
    - responds_with: [400, 422]
  mechanical:
    - name: "{route.path} validates request body"
      http:
        method: POST
        url: "http://localhost:{port}{route.path}"
        body: {}
        headers: { "Content-Type": "application/json" }
      expect: { status: [400, 422] }

- fields: ["routes.*.response"]
  for_each: route
  category: functional
  intent: >
    {route.method} {route.path} must return a body matching the declared
    shape {route.response} — every named field present; prose shapes
    become structural assertions (fields, types, container shape).
  operators:
    - produces: json

- fields: ["routes.*.method=POST"]
  for_each: route
  category: security
  intent: >
    POST {route.path} must not be vulnerable to SQL injection — user input
    never interpolated into queries, malicious input handled without
    exposing internal errors or database structure.
  mechanical:
    - name: "{route.path} resists SQL injection"
      http:
        method: POST
        url: "http://localhost:{port}{route.path}"
        body: { name: "'; DROP TABLE users; --" }
      expect: { status_not: 500 }
      # mechanical proxy only — catches crashes but not silent injection;
      # the test author must layer real injection tests on the intent above.
```

- the auth-required rule fires only when the spec also declares `auth.method`
  in `## auth`; a route claiming `auth: required` without an auth section is
  a spec inconsistency flagged at evaluation.
- `{valid_test_token}` is a synthesized placeholder — conventions per
  `operators.md`.
- the SQL-injection mechanical is deliberately shallow; security rules never
  short-circuit on a mechanical pass.
- non-CRUD verbs (WebDAV PROPFIND/REPORT, …) fire the responds-not-404 rule
  only; their XML-shaped behavior routes to `## patterns` prose (see
  `## extraction`).

### auth

inclusion: spec has `## auth`

the security block below is the service enforcing block for `common.md`'s
no-hardcoded-secrets policy.

```yaml
- fields: ["auth.method", "routes.*"]
  category: functional
  intent: >
    the registration→login→protected-access flow must work end-to-end
    without leaking credentials in responses.
  operators:
    - requires_auth: "{auth.method}"

- fields: ["auth.method", "auth.refresh"]
  category: functional
  intent: >
    tokens expire after their declared TTL (expired → 401); a configured
    refresh flow issues a new access token atomically — a used refresh
    token must not be reusable.
  operators:
    - times_out_in: "{auth.token_lifetime}"
    - responds_with: 401
    - is_idempotent: false   # used refresh token not reusable

- fields: ["routes.*.auth=none", "routes.*.method=POST"]
  category: functional
  intent: >
    a public POST that creates a resource (such as registration) must
    reject duplicate submissions with 409 — no second record, no details
    about the existing one revealed.
  operators:
    - responds_with: 409
    - is_idempotent: true

- fields: ["auth", "config"]
  category: security
  intent: >
    no hardcoded secrets, API keys, JWT secrets, or database passwords in
    source — all loaded from environment or a secret manager at runtime.
  mechanical:
    - name: "no hardcoded secrets in source"
      file_scan:
        patterns: ["*.go", "*.ts", "*.py", "*.rb"]
        forbidden: ["sk_live_", "password = \"", "secret = \"", "jwt_secret"]
        exclude: ["vendor/*", "node_modules/*", "*_test.*"]

- fields: ["routes.*.auth=required", "auth.token_lifetime"]
  for_each: route
  category: security-hardening
  tier: advisory
  intent: >
    {route.method} {route.path} must reject expired tokens with 401/403 —
    expiry validated on every request, never cached.
  operators:
    - requires_auth: "{auth.method}"
    - responds_with: [401, 403]
  mechanical:
    - name: "{route.path} rejects expired tokens"
      http:
        method: "{route.method}"
        url: "http://localhost:{port}{route.path}"
        headers: { Authorization: "Bearer {expired_test_token}" }
      expect: { status: [401, 403] }
```

- the workflow rule needs `## routes` present — it cannot exercise the flow
  against no protected routes; an auth-required route fires both this
  primitive's workflow rule and the routes primitive's auth-enforced rule.
- `is_idempotent: false` on the refresh rule is the deliberate negation form:
  scaffold "run twice, expect the second to fail".
- the public-POST 409 rule closes the auth-none-mutating-POST case
  (registration, webhook idempotency) — see the deviation catalog in
  `## extraction`.
- `{expired_test_token}` is a synthesized placeholder — conventions per
  `operators.md`.

### destructive

inclusion: any `routes.*.destructive: true`

```yaml
- fields: ["routes.*.destructive"]
  for_each: route
  category: functional
  intent: >
    {route.method} {route.path} is destructive — document the irreversible
    consequences, confirm before execution in interactive clients only, and
    include a warning header or field in the success response.
  operators:
    - is_destructive: "{routes.*.destructive_reversibility | default: irreversible}"
    - responds_with: not_404
```

policy — where service genuinely diverges from cli-tool: no interactive
confirmation prompt is required. the v7 rule scopes confirmation to
interactive clients; a service is typically called by non-interactive
consumers (other services, agents, webhooks), and a hard confirmation gate
would break those workflows. the safeguard is one of:

- a warning header/field in the success response (the caller knows this was
  the last call before destruction)
- idempotency for webhook-driven destructive actions (a re-delivered webhook
  does not re-destroy what is already gone)
- clear irreversibility prose in the spec (the patterns escape hatch)

extraction records the chosen safeguard shape; the destructive-safeguards
floor check passes when one of the three is satisfied, fails when none is.
the same `is_destructive` operator captures reversibility for both domains —
cli-tool reads it as "prompt + --yes", service as
"warning/idempotent/documented".

- composes with the auth primitive: an unauthenticated destructive call must
  still 401 first; the destructive intent applies to the authenticated path.
- when spec prose declares webhook-driven destructive behavior, derivation
  emits `is_idempotent: true` on the intent.

### data

inclusion: spec has `## data`

```yaml
- fields: ["data.tables", "routes"]
  category: functional
  intent: >
    migrations must complete without error and leave the database usable
    before the server accepts requests.
  operators:
    - exits_with: 0
  mechanical:
    - name: "migrations run successfully"
      command: "{data.migration_command}"
      expect: { exit_code: 0 }

- fields: ["data.tables.*", "routes.*"]
  for_each: table
  category: functional
  intent: >
    the full CRUD lifecycle for {table.name} must work end-to-end — create
    via POST returns an identifier, GET reads the same data back, DELETE
    succeeds, read-after-delete returns 404 — atomically, no partial state.
  operators:
    - responds_with: not_500
    - is_idempotent: false   # CRUD lifecycle is not idempotent by definition

- fields: ["data.tables.*.unique.*"]
  for_each: constraint
  category: functional
  intent: >
    creating a {table.name} record that violates the unique constraint on
    {constraint.field} must return 409 naming the duplicate field, leaving
    the original record unchanged.
  operators:
    - responds_with: 409
```

- the CRUD lifecycle composes with the routes primitive: extraction records
  the route↔table mapping in `## patterns` prose (e.g. "POST /boards creates
  a board record") so placeholder resolution can substitute routes.
- a `## data` section without `data.migration_command` is a spec
  inconsistency surfaced at evaluation.

### relationships

inclusion: any `data.tables.*.relationships.*`

the relationships field path nests **under each table** —
`data.tables.*.relationships.*` — not in a top-level `## relationships`
section. each record carries `parent`, `child`, `fk`, `on_delete`
(cascade / restrict / set null); those four fields are the surface the rules
read and substitute. depends on the data primitive (the referenced table must
exist).

```yaml
- fields: ["data.tables.*.relationships.*"]
  for_each: relationship
  category: functional
  intent: >
    deleting a {relationship.parent} record must apply the declared policy
    to its {relationship.child} records — cascade deletes them, restrict
    rejects while children exist, set null clears the foreign key — and
    leave no orphans when cascade is the policy.
  operators:
    - is_destructive: irreversible

- fields: ["data.tables.*.relationships.*"]
  for_each: relationship
  category: functional
  intent: >
    creating a {relationship.child} record that references a nonexistent
    {relationship.parent} must be rejected with 400/422 — dangling foreign
    keys must be impossible at the database or application level.
  operators:
    - responds_with: [400, 422]
```

- both rules fire on every relationship: one relationship produces two
  intents (cascade + referential integrity).
- the cascade rule carries `is_destructive: irreversible` even when the route
  is not marked `destructive: true` — the irreversibility is a property of
  the operation; the destructive primitive's safeguards still fire only when
  a route is explicitly marked.
- referential integrity composes with the CRUD lifecycle: a CREATE that
  violates integrity fails cleanly (400/422); one that respects it must then
  satisfy the lifecycle's read-back step.

### health

inclusion: spec has `health.endpoint`

```yaml
- fields: ["health.endpoint"]
  category: functional
  intent: >
    the health endpoint must return 200 with a JSON body containing at
    least a status field, respond quickly, and not depend on external
    services being available.
  operators:
    - responds_with: 200
    - produces: json
    - times_out_in: 5s
  mechanical:
    - name: "health check returns 200"
      http:
        method: GET
        url: "http://localhost:{port}{health.endpoint}"
      expect:
        status: 200
        body_json: { has_keys: ["status"] }
```

- composes with base: the server-starts rule ensures the listener is bound;
  this rule ensures the handler responds.
- the `times_out_in: 5s` bound is conservative; a stricter spec may declare
  `health.timeout_ms` to override, preferred when present.
- health is the *server's* readiness, not the upstream's — a deep health
  check that touches the database is flagged as a `real_world_gap` unless the
  spec explicitly declares it. external services are deliberately out of
  scope; upstream dependency checks would belong to a future `readiness`
  section, which v7 does not specify.

## extraction

> stripped from build bundles — describe-stage context only. this is the
> reverse view (existing code → spec field); `## rules` above is the forward
> view and governs when the two disagree about which fields exist.

extraction is lossy and heuristic. capture observable behavior, not
implementation. when you can't tell, record the uncertainty in the spec's
`## extraction-notes` appendix rather than guessing into the fields.

### is this a service?

signals it is:
- a long-running process that binds a port and serves HTTP
- a router with registered routes/handlers (Go net/http or chi/gin/echo,
  Node express/fastify, Rails, Django, FastAPI)
- persistence (a database, migrations) and/or auth middleware

signals it is NOT (correct the auto-detection if you see these):
- it exits per invocation and has subcommands → `cli-tool`
- it speaks JSON-RPC over stdio and exposes tools/resources → `mcp-server`
- it's a static site or a batch/cron job with no request surface → out of domain

### what to read first

- the router / route registration (the whole `routes` surface: method, path, auth)
- auth middleware (method, where it runs in the chain, token config, registration)
- the data layer — migrations, table definitions, foreign keys, unique constraints
- the health endpoint and any readiness/liveness checks
- external integrations (stripe, email, queues) and how failures degrade
- config / env loading (for the no-hardcoded-secrets floor item)
- the test harness — how the db is reset, how tokens are minted, how the server
  is started for tests (this becomes `## testing_infrastructure`)
- the dependency manifest + lockfile (go.sum, package-lock.json, Gemfile.lock)

### section-by-section

`# name`, `## stack`, `## routes` are required; `## data`, `## relationships`,
`## auth`, `## health`, `## external`, `## config`, `## deployment`,
`## testing_infrastructure`, `## patterns` appear when present (the no-rule
sections are listed under `## rules` above).

| spec section / field | look for in code | notes |
|---|---|---|
| `# {name}` + description | service name, README | one sentence on what it serves |
| `## stack` build/test/start | Makefile/scripts, the start command + port | record the start command (tests need it) |
| `## routes` `routes.*` method/path | route registration table | enumerate every route; mark `auth: required`, `destructive: true` |
| `routes.*.response` | handler return / serializer | prose shape is fine — note fields/types |
| `## data` tables / migrations / `migration_command` | schema files, migration runner | the command that runs migrations |
| `## relationships`, recorded at `data.tables.*.relationships.*` | foreign keys + ON DELETE actions | per relationship record `parent`, `child`, `fk`, `on_delete` (cascade/restrict/set null) — this exact path fires the cascade + referential-integrity rules; the reference spec nests relationships under each table, not in a separate top-level section |
| `data.tables.*.unique.*` | unique constraints / indexes | each becomes a 409-on-duplicate intent |
| `## auth` method / token_lifetime / refresh | auth middleware + token issuance | record TTL and whether refresh exists; registration is modeled via the public-POST route rules, not an `auth` field |
| `## health` endpoint | health/readiness handler | the path + what it checks |
| `## testing_infrastructure` | the test harness | db_reset, db_seed, token_generate, expired_token_generate, server_start, port (key names illustrative; this section carries no derivation rules — it's test-setup context) |

### common deviations to flag in extraction-notes

- **non-CRUD HTTP verbs.** the route rules assume REST CRUD. WebDAV/CardDAV
  (PROPFIND, REPORT, MKCOL, PROPPATCH) and other non-CRUD methods fire the basic
  "route responds / auth enforced" rules but their real behavior is XML
  request/response shapes that belong in `## patterns` prose. flag this — it's the
  a service case surfaced.
- **event-driven / webhook architectures.** a webhook-driven service (e.g.
  Telnyx/Stripe webhooks triggering background jobs) isn't request→response CRUD.
  routes still respond (webhook routes often authenticate via a shared token
  rather than the user auth scheme), but the meaningful behavior is the
  event→job→side-effect sequence — capture it as workflow intent prose, and note
  the destructive/idempotency expectations for webhook handlers.
- **stateful-test infrastructure burden.** service tests need a real database,
  migrations, a started server, and minted tokens. if the repo's tests reveal how
  this is done, capture it in `## testing_infrastructure` precisely — a builder
  without it will infer (slower, flakier). if it's absent, flag that the builder
  will have to invent the harness.
- **auth-none routes that still mutate.** a public POST (registration, webhook)
  that creates records needs duplicate-rejection (409) behavior; capture it and
  note the floor implication ("sensitive operations require auth" may flag a
  data-mutating route with no auth section).
- **external-service degradation.** timeouts and fallbacks for third-party calls
  are uniquely valuable behavior — capture them as patterns prose.

### non-firing rules

routes-only services with no `data`/`relationships`/`auth` still fire the route,
health, structural (build / no-placeholder / server-starts), POST body-validation,
POST injection, response-shape, and performance rules — just not the data,
relationship, or auth-workflow rules. record which rule families don't fire and why
(no data layer, no auth section) rather than padding the spec with empty sections.

### coverage check (before finishing)

- does every field map to behavior observable in the source, migrations, or tests?
- did you capture every route, or truncate a large table of them?
- are non-CRUD verbs, webhook flows, and degradation behavior pushed into
  `## patterns` prose rather than forced into CRUD fields?
- is the test harness captured in `## testing_infrastructure`, or its absence flagged?
- did you check the dependency manifest/lockfile? pinned exact versions + a
  committed lockfile satisfy the dependency-pinning floor item (the round-2 axios
  gap) — note the state alongside the config→no-secrets check.
- are all deviations and non-firing rules recorded in the spec's
  `## extraction-notes` appendix?
