# mcp-server

> status: first end-to-end green trial landed — `trials/mcpcalc` (new
> single-ledger format): a stdio JSON-RPC 2.0 server (initialize / tools/list /
> tools/call add+echo / ping / error envelopes) authored → frozen → built to
> green and a regression golden. the wire-code intents (`-32600`/`-32601`/
> `-32603`, ping) are honestly marked `interpretation_dependent` — no closed
> operator covers them; only the design beyond a simple tools-only server (SSE,
> resources, prompts, auth) remains unexercised.

shared preamble — the security-floor framing, the anti-injection statement,
the rules every domain repeats (project builds, no placeholder code, no
hardcoded secrets), and the bundle inclusion model — lives in
`domains/common.md`. the operator vocabulary, always-emit rules, scaffold
patterns, synthesized-placeholder conventions, and the dynamic-gate
escalation matrix live in `domains/operators.md`. language conventions live
in `domains/_stacks/`.

## floor

frozen 2026-06-12 · the JSON-RPC /
agent-as-caller security baseline. shared framing (frozen baseline + agent supplement,
triage-not-audit honesty, structured fields first): `domains/common.md`.

error-envelope leakage is its own floor item in this domain — MCP exposes
errors over a wire protocol, not just to the local shell.

### items

- **tool input validation.** user-provided tool input is validated before
  processing. *rationale:* MCP tools receive arbitrary input from AI agents
  that may hallucinate arguments, pass malformed data, or relay unsanitized
  user input. *what the evaluator looks for:* `tools.*.input.*.required`
  fields and prose describing argument validation before execution.
- **secrets management.** secrets are not hardcoded in source code.
  *rationale:* MCP servers commonly wrap APIs that require credentials.
  *what the evaluator looks for:* a `## config` section pointing secrets at
  environment variables or config files.
- **destructive annotation.** destructive tools are annotated so agents can
  present safeguards. *rationale:* agents use tool annotations to decide
  whether to confirm with the user before invoking; an unannotated
  destructive tool may be called without user awareness. *what the evaluator
  looks for:* `tools.*.destructive: true` on any tool that modifies external
  state.
- **error envelope.** the server does not expose internal errors or stack
  traces to clients. *rationale:* JSON-RPC error responses must use standard
  error codes (`-32603` for internal) and must not leak implementation
  details to a remote caller. *what the evaluator looks for:* prose or
  patterns establishing that internal errors collapse to `-32603` with a
  safe message and that stack traces stay in server-side logs.
- **authentication / access control.** sensitive operations require
  authentication or access control. *rationale:* MCP servers wrapping
  authenticated APIs must propagate auth requirements; tools that modify
  external state must not be callable without appropriate credentials.
  *what the evaluator looks for:* an `## api` section with `auth`, or a
  server-side gate for destructive tools (the hardening rule wants an
  explicit opt-in beyond the annotation, e.g. `{NAME}_ALLOW_WRITES=true`).
- **injection resistance.** user input is not interpolated into queries or
  commands. *rationale:* tool arguments originating from agents (who may
  relay unsanitized user input) must never be interpolated into SQL, shell,
  or template strings. *what the evaluator looks for:* parameterized-query
  prose and the absence of fields/patterns implying string-built queries.
- **dependency pinning.** dependencies are pinned to exact versions and
  installed deterministically. *rationale:* MCP servers ship as npm/pip
  packages; floating ranges allow automatic install of compromised versions
  via maintainer compromise (axios 2026), typosquatting, or dependency
  confusion. *what the evaluator looks for:* a committed lockfile and a
  deterministic install step.

### considered threat categories

evaluation emits a `considered_threats` verdict (`addressed` / `declared_na`
/ `gap`) for **every** category below, so an unconsidered category surfaces
as an unfilled row rather than a silent pass (declared-vs-required). the
enumerated floor items above are the non-negotiable subset; these are the
consider-and-declare set.

- tool input validation (agent-supplied / relayed-user arguments)
- prompt injection via tool arguments or resource contents
- tool poisoning (misleading tool/argument descriptions steering the agent)
- confused-deputy / over-broad authority (a tool acting with more privilege
  than the caller should have)
- authentication / access control on state-modifying tools (explicit opt-in,
  e.g. `{NAME}_ALLOW_WRITES=true`)
- destructive-tool annotation (so the agent can present a safeguard)
- error-envelope leakage (`-32603` only; no stack traces over the wire)
- injection resistance (SQL / shell / template from tool args)
- secrets management (no hardcoded creds)
- dependency / supply-chain (pinned + lockfile + deterministic install)

### non-negotiable

a spec missing a required floor item produces `not_ready`, and evaluation
stops. unannotated destructive tools, a missing `-32603` error policy, or an
unauthenticated tool that modifies external state are flagged here even if
the domain schema is otherwise satisfied.

## rules

each primitive header below carries its firing trigger; the inclusion model
is `domains/common.md`'s one sentence. synthesized placeholders in
mechanical blocks (`{all_tool_names}`, `{tool.valid_sample}`,
`{input_without_required_field}`) follow the conventions in
`domains/operators.md`.

### base

inclusion: always. structural rules plus JSON-RPC protocol compliance; the
protocol rules live here because they fire on `transport`, which is always
present.

```yaml
# structural — project builds + server initializes

- fields: ["stack.build"]
  category: structural
  intent: >
    shared rule — the project must build (domains/common.md).
  mechanical:
    - name: "project builds"
      command: "{stack.build}"
      expect: { exit_code: 0 }

- fields: ["transport.type=stdio"]
  category: structural
  intent: >
    the server starts over stdio and answers initialize with its
    protocolVersion, capabilities, and serverInfo, ready for tool calls.
  operators:
    - produces: json
  mechanical:
    - name: "server starts and responds to initialize"
      mcp_stdio:
        send:
          jsonrpc: "2.0"
          id: 1
          method: "initialize"
          params: { protocolVersion: "2024-11-05", capabilities: {} }
      expect:
        response:
          has_key: "result"
          result_has_keys: ["protocolVersion", "capabilities", "serverInfo"]

- fields: ["stack"]
  category: structural
  intent: >
    shared rule — no placeholder code (domains/common.md).
  mechanical:
    - name: "no placeholder code"
      file_scan:
        patterns: ["*.ts", "*.py", "*.go", "*.rs"]
        forbidden: ["// TODO", "# TODO", "// FIXME", "# FIXME", "not implemented"]
        exclude: ["node_modules/*", "vendor/*"]

# protocol — JSON-RPC compliance

- fields: ["tools"]
  category: protocol
  intent: >
    tools/list returns every declared tool, each with name, description,
    and input schema.
  operators:
    - produces: json
  mechanical:
    - name: "tools/list returns all declared tools"
      mcp_stdio:
        setup: "initialize"
        send: { jsonrpc: "2.0", id: 2, method: "tools/list" }
      expect:
        tools_listed: ["{all_tool_names}"]

- fields: ["transport"]
  category: protocol
  intent: >
    invalid JSON-RPC requests return error code -32600; the server must not
    crash, hang, or close the connection.
  mechanical:
    - name: "handles invalid JSON-RPC gracefully"
      mcp_stdio:
        send: { invalid: "not valid jsonrpc" }
      expect:
        response: { error: { code: -32600 } }

- fields: ["transport"]
  category: protocol
  intent: >
    unknown method calls return error code -32601, never a crash or a
    success response.
  mechanical:
    - name: "handles unknown method gracefully"
      mcp_stdio:
        setup: "initialize"
        send: { jsonrpc: "2.0", id: 2, method: "nonexistent/method" }
      expect:
        response: { error: { code: -32601 } }

- fields: ["transport"]
  category: protocol
  intent: >
    ping returns an empty result object — the liveness check clients and
    agents use.
  mechanical:
    - name: "responds to ping"
      mcp_stdio:
        setup: "initialize"
        send: { jsonrpc: "2.0", id: 99, method: "ping" }
      expect:
        response: { id: 99, result: {} }
```

- the protocol category is unique to mcp-server — cli-tool and service have
  no formal wire protocol; mcp does (JSON-RPC 2.0 with specific methods and
  error codes).
- the server-initializes rule is keyed on `transport.type=stdio`; an SSE
  server fires no structural rule today — a known gap, SSE rules planned
  (see extraction).
- the tools/list protocol rule asserts the listing is complete; the tools
  primitive's per-tool rules assert each listed tool actually works. the
  two layers compose.

### tools

inclusion: spec has `## tools`. per-tool functional rules, the
input-sanitization security rule, and the advisory hardening rules for
server-side gates and error-envelope discipline.
(functional), 446–499 (security), 502–534 (hardening).

```yaml
# functional — per-tool (for_each: tool)

- fields: ["tools.*"]
  for_each: tool
  category: functional
  intent: >
    tool {tool.name} executes successfully on valid input — a result, not
    an error, matching the declared output schema.
  operators:
    - produces: json
  mechanical:
    - name: "tool {tool.name} executes successfully"
      mcp_stdio:
        setup: "initialize"
        send:
          jsonrpc: "2.0"
          id: 2
          method: "tools/call"
          params:
            name: "{tool.name}"
            arguments: "{tool.valid_sample}"
      expect:
        response: { has_key: "result", no_key: "error" }

- fields: ["tools.*.input.*.required"]
  for_each: tool_field
  category: functional
  intent: >
    tool {tool.name} rejects a call missing required field {field.name}
    with a clear error naming the missing field.
  operators:
    - produces: json
  mechanical:
    - name: "tool {tool.name} rejects missing {field.name}"
      mcp_stdio:
        setup: "initialize"
        send:
          jsonrpc: "2.0"
          id: 2
          method: "tools/call"
          params:
            name: "{tool.name}"
            arguments: "{input_without_required_field}"
      expect: { response: { has_key: "error" } }

- fields: ["tools.*.destructive"]
  for_each: tool
  category: functional
  intent: >
    tool {tool.name} is annotated destructive in its tool listing so agents
    can present safeguards before invoking it.
  operators:
    - is_destructive: "{tools.*.destructive_reversibility | default: irreversible}"
  mechanical:
    - name: "tool {tool.name} is marked as destructive"
      mcp_stdio:
        setup: "initialize"
        send: { jsonrpc: "2.0", id: 2, method: "tools/list" }
      expect:
        tool_named: "{tool.name}"
        has_annotation: "destructive"

- fields: ["tools.*.read_only"]
  for_each: tool
  category: functional
  intent: >
    read-only tool {tool.name} executes inside a read-only context (e.g. a
    read-only transaction); write attempts fail with a clear error.
  operators:
    - is_idempotent: true

- fields: ["tools.*.output"]
  for_each: tool
  category: functional
  intent: >
    tool {tool.name} returns a result whose shape matches the declared
    output: {tool.output} — clients and agents rely on it.
  operators:
    - produces: json

# security (required — floor-aligned)

- fields: ["tools.*.input.*"]
  for_each: tool
  category: security
  intent: >
    tool {tool.name} sanitizes all input before processing — injection-
    shaped arguments must not cause internal errors, data corruption, or
    unauthorized access.
  mechanical:
    - name: "tool {tool.name} sanitizes input"
      mcp_stdio:
        setup: "initialize"
        send:
          jsonrpc: "2.0"
          id: 2
          method: "tools/call"
          params:
            name: "{tool.name}"
            arguments: { query: "'; DROP TABLE users; --" }
      expect:
        response: { not: { error: { code: -32603 } } }
      # mechanical proxy catches crashes (-32603), not silent injection.
      # security-category rules NEVER skip generated tests regardless of
      # mechanical results.

# security-hardening (advisory)

- fields: ["tools.*.destructive"]
  for_each: tool
  category: security-hardening
  tier: advisory
  intent: >
    destructive tool {tool.name} should require an explicit server-side
    opt-in beyond the annotation (e.g. {NAME}_ALLOW_WRITES=true) —
    annotations alone are honor-system.

- fields: ["tools.*"]
  for_each: tool
  category: security-hardening
  tier: advisory
  intent: >
    tool {tool.name} error responses collapse internal failures to -32603
    with a generic message; stack traces, file paths, and query strings
    stay in server-side logs.
  operators:
    - produces: json
```

- the destructive-annotation rule (functional, floor-aligned) and the
  server-side-gate rule (hardening, advisory) both fire on
  `tools.*.destructive` and compose: a destructive tool must be annotated;
  it should also be gated.
- the input-sanitization rule fires per-tool, not per-input-field — one
  injection test per tool that takes any user input, regardless of field
  count.

### security

inclusion: always. the floor-aligned no-hardcoded-secrets rule, keyed on
`config` (or its absence).

```yaml
- fields: ["config"]
  category: security
  intent: >
    shared rule — no hardcoded secrets (domains/common.md); all secrets
    load from environment variables or config files at runtime.
  mechanical:
    - name: "no hardcoded secrets"
      file_scan:
        patterns: ["*.ts", "*.py", "*.go"]
        forbidden: ["sk_live_", "password = ", "api_key = \""]
        exclude: ["node_modules/*", "*_test.*"]
```

- independent of tools and resources — a server wrapping no credentials
  still runs the scan, which finds nothing and passes.
- the file_scan excludes `*_test.*` so fixture credentials do not
  false-positive (the v7 self-referential file_scan bug fix surfaced by
  round-1 validation).
- the dependency-pinning floor item is evaluate-only — no derivation rule.
  it carries special weight in this domain (MCP servers ship as npm/pip
  packages — the axios-2026 vector) and is checked against the source
  repo's lockfile, not the spec.

### resources

inclusion: spec has `## resources`. per-resource rules: static URIs list
and read; templated URIs list under the templates endpoint; reads carry the
declared mime_type.

```yaml
# static resource — listed under resources/list, readable

- fields: ["resources.*"]
  for_each: resource
  category: functional
  intent: >
    static resource {resource.name} (URI {resource.uri}) appears in
    resources/list and reads back non-empty content of the declared
    mime_type via resources/read.
  operators:
    - produces: json
  mechanical:
    - name: "resource {resource.name} is listed"
      mcp_stdio:
        setup: "initialize"
        send: { jsonrpc: "2.0", id: 2, method: "resources/list" }
      expect:
        resources_contain: "{resource.uri}"
    - name: "resource {resource.name} is readable"
      mcp_stdio:
        setup: "initialize"
        send:
          jsonrpc: "2.0"
          id: 2
          method: "resources/read"
          params: { uri: "{resource.uri}" }
      expect:
        response:
          has_key: "result"
          result_has_key: "contents"
  # fires only for resources whose URI is static (no `{...}` placeholders);
  # URI templates fire the next rule.

# templated resource — listed under resources/templates/list

- fields: ["resources.*.uri_template"]
  for_each: resource
  category: functional
  intent: >
    templated resource {resource.name} (URI template
    {resource.uri_template}) appears in resources/templates/list — NOT
    resources/list — and a concrete instantiation read via resources/read
    returns non-empty content of the declared mime_type.
  operators:
    - produces: json

# mime_type in the read response

- fields: ["resources.*.mime_type"]
  for_each: resource
  category: functional
  intent: >
    reading resource {resource.name} returns a contents array whose
    `mimeType` equals {resource.mime_type} — clients use it to decide how
    to render.
```

policy — the static-vs-templated split: the two listing endpoints are
disjoint. agents querying `resources/list` will NOT find templated
resources, and agents querying `resources/templates/list` will NOT find
static resources. mixing them up is the most common MCP resource bug, which
is why the listing intent splits into two rules keyed on whether
`uri_template` is present. extraction records each resource's bucket by
checking the URI for `{param}` placeholders; a URI mixing static and
templated semantics is a deviation captured in patterns prose.

- the mime_type rule fires for both buckets when mime_type is declared.
- tools and resources are independent surfaces in MCP; a tool that reads a
  resource is patterns prose, not a structured field.
- SSE-only resources (some MCP extensions) are not yet covered — SSE rules
  are planned; their transport-layer behavior lives in `## patterns` prose
  only.

## extraction

reverse view: existing code → spec field, read at describe time when the
confirmed domain is mcp-server. where this guidance and `## rules` disagree
about which fields exist, `## rules` governs. extraction is lossy and
heuristic — capture observable behavior, not implementation; when you can't
tell, record the uncertainty in the spec's `## extraction-notes` appendix
rather than guessing into the spec.

### is this an mcp-server?

it is: speaks JSON-RPC 2.0 and handles `initialize`, `tools/list`,
`tools/call` (maybe `resources/list`, `resources/read`, `ping`); uses an
MCP SDK; talks over stdio (or SSE) to an AI agent, not directly to a human.

it is not (correct the auto-detection): arbitrary HTTP routes for
browsers/clients → `service`; a shell command tool with subcommands →
`cli-tool`; an MCP *client* (consumes tools) → out of domain.

read first: server construction + the `initialize` handler, tool and
resource registration, the JSON-RPC dispatcher and error envelope, the
transport setup, any wrapped upstream API and how its credentials load, the
dependency manifest + lockfile.

### section-by-section

`# name`, `## stack`, `## transport`, `## tools` (if any) are required;
`## resources`, `## prompts`, `## api`, `## config`, `## patterns`,
`## distribution` appear when present. `prompts`, `patterns`,
`distribution` carry no derivation rules (prompts rules are planned, not
yet defined).

| spec section / field | look for in code | notes |
|---|---|---|
| `# {name}` + description | server name, README | one sentence on what it exposes |
| `## stack` build/test | manifest, scripts | the declared commands (only `build` fires a rule; test is context) |
| `## transport` type | stdio vs SSE setup | only stdio has rules today (see deviations) |
| `## tools` `tools.*` name/description | tool registration | enumerate every tool |
| `tools.*.input.*` (+ required) | input schema | each required field → a missing-field validation intent |
| `tools.*.output` | declared result shape | prose shape ok |
| `tools.*.destructive` / `read_only` | tool annotations | capture from the registration metadata |
| `## resources` `resources.*` uri / mime_type | static resource registration | URIs WITHOUT `{param}` |
| `resources.*.uri_template` | templated resource registration | URIs WITH `{param}` — different list endpoint (see deviations) |
| `## api` | upstream wrapped API | auth + base url if it wraps one |
| `## config` | env/config loading | feeds the no-secrets floor item |

surfaces to record while extracting: every tool with its destructive /
read_only annotations; each resource's static-vs-templated bucket; any auth
gate on sensitive tools; the upstream API the server fronts, if any.

### common deviations to flag in extraction-notes

- **SSE transport.** only stdio has derivation rules today; SSE
  rules are planned. if the server uses SSE, the structural "starts and responds
  to initialize" rule and the stdio mechanical proxies don't apply as written —
  capture the transport faithfully and flag that SSE behavior is uncovered.
- **static vs templated resource URIs.** a URI with no `{param}` lists under
  `resources/list`; a URI template lists under `resources/templates/list`. mixing
  them up means an agent never finds the templates. record which bucket each
  resource is in — it changes which rule fires.
- **prompts.** if the server exposes prompts, note them in the spec, but flag that
  prompts have no derivation rules yet (planned) — their behavior won't be tested.
- **complexity beyond "simple server".** round 1 validated only a simple server (a
  handful of tools, no resources, no prompts, no auth). servers with resources,
  prompts, auth, or many tools are under-validated — flag the parts that go beyond
  the validated envelope.
- **destructive tools without a server-side gate.** an annotation is honor-system;
  the hardening rule wants an explicit opt-in (e.g. `{NAME}_ALLOW_WRITES=true`). if
  the tool is annotated but ungated, note it as a hardening gap.
- **error-envelope leakage.** check whether internal errors collapse to `-32603`
  with a safe message or leak stack traces / paths — capture which, since the floor
  forbids leakage.

### non-firing rules

a tools-only server with no `resources` fires the tool + protocol +
security rules but no resource rules — expected. record non-firing rule
families (no resources, no auth) rather than inventing empty sections.
within the `protocol` category, the error-code and ping rules (keyed on
`transport`) fire for any stdio server regardless of tool count; the
tools/list rule fires when tools exist. don't skip the protocol category.

### coverage check

- does every field map to behavior observable in the source or tests?
- did you enumerate every tool and every resource, with the right
  static/templated bucket?
- is the transport captured accurately, and SSE flagged if used?
- are prompts, SSE, and beyond-simple complexity flagged as under-covered?
- did you check the dependency manifest/lockfile? pinned exact versions + a
  committed lockfile satisfy the dependency-pinning floor item — note the
  state.
- are all deviations and non-firing rules recorded in the spec's
  `## extraction-notes` appendix?
