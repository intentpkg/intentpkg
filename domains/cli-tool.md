# cli-tool

a command-line program that registers subcommands and exits per invocation —
typically wrapping a REST API, or reading/writing local files and config, from
the shell. `## floor` and `## rules` ship in build bundles; `## extraction` is
authoring-only. shared rules, the shared security-floor preamble, the
anti-injection rule, and the bundle inclusion model live in `common.md`; the
operator vocabulary and everything about it lives in `operators.md`.

## floor

floor-version: 1 — content note: the item enumeration and the
considered-threat categories below are carried substantively verbatim from the
pre-migration cli-tool floor; wording that named retired skill files was
neutralized, and no item or category was added, removed, or weakened. any
change to an item or category bumps this version.

shared preamble (the frozen-baseline-plus-supplement model and the honest
framing): `common.md`. cli-tool applies the shared items in shell-tool
context.

### items

- **authentication.** sensitive operations require authentication.
  *what the evaluator looks for:* a spec section that declares an
  authentication scheme (`api.auth` and its `fields`), and that commands
  affecting user-specific resources route through it.
- **input validation.** user-provided input is validated before processing.
  *what the evaluator looks for:* `commands.*.*.args` declared with required
  args, and prose/fields establishing that arg parsing rejects unknown values
  before any side effect.
- **secrets management.** secrets are not hardcoded in source code.
  *what the evaluator looks for:* the credential chain in
  `config.credential_chain`, `api.fields` pointing at env/flag/file sources,
  and no spec field that embeds a credential value.
- **destructive safeguards.** irreversible operations have confirmation
  safeguards. *what the evaluator looks for:* every command with
  `destructive: true` either declares an interactive prompt (or notes its
  reversibility — a recoverable destructive op is lower-risk; see the
  reversibility policy under `## rules`) and an automation bypass (`--yes`).
- **injection resistance.** user input is not interpolated into shell
  commands. *what the evaluator looks for:* spec fields or patterns prose
  establishing that arg values reach subprocess invocations via argv arrays,
  not via shell string interpolation.
- **dependency pinning.** dependencies are pinned to exact versions and
  installed deterministically. *what the evaluator looks for:* a committed
  lockfile and a `stack.build` step that installs from it; this is
  evaluator-only (no derivation rule fires from a spec field) — record
  pass/missing from inspection of the source repo's dependency manifest.

### considered threat categories

verdict mechanics — the `considered_threats` block, one
`addressed` / `declared_na` / `gap` verdict per category, the
unfilled-row-is-the-signal discipline — are the shared preamble's
(`common.md`); the cli-tool checklist is:

- authentication & credential handling
- input validation (args, flags, stdin)
- secrets management (no hardcoded creds; safe on-disk storage)
- destructive-operation safeguards (confirmation / `--yes` / reversibility)
- shell/command injection resistance (argv arrays, not string interpolation)
- dependency / supply-chain (pinned + lockfile + deterministic install)
- path & symlink traversal (config/output paths, archive extraction)
- argument injection into the wrapped API or subprocess
- output / credential leakage (secrets on stdout, in logs, or in `--verbose`)
- config-file permissions & TOCTOU (0600/0700; atomic writes)

fail-closed handling of a missing required item, the honest framing, and the
anti-injection rule: shared preamble in `common.md`.

## rules

grouped by the recognized rule groups (the former primitives) — the `###`
headers below are the registry. each group states its firing trigger; the
bundle inclusion model lives in `common.md`, so the `inclusion:` lines below
are firing triggers, not bundle filters. the operator vocabulary, the
deterministic always-emit rules, the operator-to-scaffold patterns, the
dynamic-gate escalation matrix, and the synthesized-placeholder conventions
(`{all_group_names}`, `{first_api_command}`, `{auth_env_vars}`,
`{required_args_placeholder}`) live in `operators.md`.

rule independence, no-precedence, and non-firing semantics are the inclusion
model's (`common.md`); cli-tool specifics: base and commands both reach
`commands.*` (both fire, complementary behaviors), and non-firing rules are
recorded in `non_firing_rules` per group of origin. the `## agent`,
`## patterns`, and `## distribution` spec sections carry no derivation rules —
they are LLM context that flows into test authoring as prose.

**command binding is depth-2.** `for_each: command` rules bind `commands.*.*`
(`group > cmd`). depth-1 commands (a bare `version`) are recorded under the
synthetic root group — `commands._root.<cmd>`, annotated
`synthetic_root: true` — so the per-command rules fire; the synthetic group is
invisible everywhere else: `for_each: group` rules skip it and `{group}`
renders empty in invocations (`./{name} version`, never `./{name} _root
version`). depth-3 subtrees (`group > sub > cmd`) are captured in the spec at
their true depth and surface as a recorded `non_firing_rules` inventory of
skipped commands. depth-general (`commands.**`) binding is roadmap, gated on
one green unflattened re-derivation trial.

### base

inclusion: always

```yaml
# structural — shared policies (common.md); enforcing blocks live here

- fields: ["stack.build"]
  category: structural
  intent: >
    the project compiles without errors via the declared build command
    (shared policy: common.md).
  mechanical:
    - name: "project builds"
      command: "{stack.build}"
      expect: { exit_code: 0 }

- fields: ["stack"]
  category: structural
  intent: >
    no placeholder code anywhere — no TODO/FIXME markers, no unimplemented
    stubs (shared policy: common.md).
  mechanical:
    - name: "no placeholder code"
      file_scan:
        patterns: ["*.go", "*.rs", "*.ts", "*.py"]
        forbidden: ["// TODO", "FIXME", "not implemented", "unimplemented!"]
        exclude: ["vendor/*", "target/*", "node_modules/*", "*_test.*"]

# structural — cli-tool-specific

- fields: ["name", "stack.build"]
  category: structural
  intent: >
    after building, a runnable executable must exist at ./{name} or
    ./bin/{name}.
  mechanical:
    - name: "binary exists after build"
      command: "test -x ./{name} || test -x ./bin/{name}"
      expect: { exit_code: 0 }

# functional — version + help

- fields: ["name"]
  category: functional
  intent: >
    {name} version prints the program's version string and exits 0.
  operators:
    - exits_with: 0
    - produces: text
  mechanical:
    - name: "version command"
      command: "./{name} version"
      expect: { exit_code: 0, stdout_contains: "v" }

- fields: ["commands"]
  category: functional
  intent: >
    {name} --help lists every top-level command group defined in the spec.
  operators:
    - exits_with: 0
  mechanical:
    - name: "help lists all command groups"
      command: "./{name} --help"
      expect:
        exit_code: 0
        stdout_contains: ["{all_group_names}"]

- fields: ["commands.*"]
  for_each: group
  category: functional
  intent: >
    {name} {group} --help lists the {group} group's subcommands and exits 0.
  operators:
    - exits_with: 0
  mechanical:
    - name: "{group} --help lists subcommands"
      command: "./{name} {group} --help"
      expect: { exit_code: 0 }

# performance (advisory — measurement-only by design)

- fields: ["stack.build", "name"]
  category: performance
  tier: advisory
  intent: >
    measure and report binary size for human evaluation; no pass/fail.
  mechanical:
    - name: "binary size"
      measure: "wc -c < ./{name}"
      unit: bytes
      report: true

- fields: ["name"]
  category: performance
  tier: advisory
  intent: >
    measure and report startup time (--help under a second is the bar);
    no pass/fail.
  mechanical:
    - name: "startup time"
      measure: "time ./{name} --help"
      unit: milliseconds
      report: true
```

### api

inclusion: spec has `## api` (with at least `api.base_url` + `api.auth`)

```yaml
# functional — exit codes that depend on api

- fields: ["exit_codes.3", "api.auth"]
  category: functional
  intent: >
    missing or invalid credentials exit with code 3 ({exit_codes.3}), not 1,
    with a message naming the auth failure and how to configure credentials.
  operators:
    - exits_with: 3
    - requires_auth: "{api.auth}"
    - writes_to: stderr
  mechanical:
    - name: "missing auth exits 3"
      command: "./{name} {first_api_command}"
      env: { "{auth_env_vars}": "" }
      expect: { exit_code: 3 }

- fields: ["exit_codes.2", "api"]
  category: functional
  intent: >
    an API/network failure exits with code 2 ({exit_codes.2}), not 1, with a
    message that distinguishes API errors from user errors.
  operators:
    - exits_with: 2
    - writes_to: stderr
  mechanical:
    - name: "api error exits 2"
      command: "./{name} {first_api_command}"
      env: { "{auth_env_vars}": "invalid_deliberately" }
      expect: { exit_code: 2 }

# functional — auth scheme implementation

- fields: ["api.auth"]
  category: functional
  intent: >
    requests implement {api.auth} with credentials from the credential chain
    only (never hardcoded) — http_basic sends Authorization Basic
    base64(user:pass); bearer sends Authorization Bearer token;
    api_key_header sends the credential in the header named by
    api.fields.header_name; jwt_rs256 signs with the chain's private key;
    service_account exchanges a service-account file for a short-lived token
    per request — and upstream auth failures produce exit code 3.
  operators:
    - requires_auth: "{api.auth}"

# security (required — floor-aligned; shared policy: common.md)

- fields: ["api.auth"]
  category: security
  intent: >
    no hardcoded credentials, API keys, tokens, or passwords in source; all
    secrets load from the credential chain at runtime (shared policy:
    common.md).
  mechanical:
    - name: "no hardcoded credentials"
      file_scan:
        patterns: ["*.go", "*.rs", "*.ts", "*.py"]
        forbidden: ["sk_live_", "sk_test_", "AKIA", "password = \"", "token = \""]
        exclude: ["vendor/*", "*_test.*", "target/*"]

# security-hardening (advisory)

- fields: ["api.auth", "config"]
  category: security-hardening
  tier: advisory
  intent: >
    credential values never appear in logs, error messages, or debug traces;
    configuration display masks or omits secrets.
```

policy notes:

- the operator annotations carry the spec's actual values: `exits_with`
  substitutes the spec's number when a tool's mapping diverges from the rule
  prose (the namectl-v2 / sgx exit-code drift), and `writes_to(stderr)`
  encodes the stderr hint-line pattern (a real extraction case).
- dependency pinning has no derivation rule — it is a floor item only (see
  `## floor`).

### commands

inclusion: spec has `## commands`

```yaml
# functional — unknown command

- fields: ["exit_codes.1"]
  category: functional
  intent: >
    an unknown or nonexistent command exits with code 1 ({exit_codes.1}) and
    prints a helpful error suggesting valid commands.
  operators:
    - exits_with: 1
    - writes_to: stderr
  mechanical:
    - name: "unknown command exits 1"
      command: "./{name} nonexistent_command_xyz"
      expect: { exit_code: 1 }

# functional — per-command rules (for_each: command)

- fields: ["commands.*.*.args"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} validates required arguments before executing; a missing
    required argument produces a clear error naming it and a non-zero exit.
  operators:
    - exits_with: 1
    - writes_to: stderr
  mechanical:
    - name: "{group} {cmd} without required arg exits 1"
      command: "./{name} {group} {cmd}"
      expect: { exit_code: 1 }

- fields: ["commands.*.*.method", "commands.*.*.path"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} invokes {commands.*.*.method} {commands.*.*.path} on the
    API rooted at api.base_url, substituting path parameters from arguments;
    successful responses produce output formatted per --output, and non-2xx
    statuses propagate to the exit code per the exit_codes table.
  operators:
    - requires_auth: "{api.auth}"
    - produces: "{output.default_pipe}"
  note: >
    composes with the api group; a declared method/path with no api section
    is a spec inconsistency to flag.

- fields: ["commands.*.*.flags"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} accepts every declared flag — parsed correctly, overriding
    the relevant default, listed in --help — and an unrecognized flag
    produces a clear error and exit 1.
  operators:
    - exits_with: 1
```

### destructive

inclusion: any `commands.*.*.destructive: true`

```yaml
- fields: ["commands.*.*.destructive"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} blocks on an interactive confirmation that describes what
    will happen and requires explicit consent; declining aborts with a
    non-zero exit; --yes bypasses the prompt for automation pipelines.
  operators:
    - blocks_on: stdin
    - is_destructive: "{commands.*.*.destructive_reversibility | default: irreversible}"
    - exits_with: 1
    - writes_to: stderr
  mechanical:
    - name: "{group} {cmd} prompts for confirmation"
      command: "echo n | ./{name} {group} {cmd} {required_args_placeholder}"
      expect: { exit_code: 1, stderr_contains: ["confirm", "y/N"] }
    - name: "{group} {cmd} --yes skips confirmation"
      command: "./{name} {group} {cmd} {required_args_placeholder} --yes --dry-run"
      expect: { exit_code: 0 }
```

reversibility policy (a real extraction case): `destructive: true` may mark
recoverable operations (a CDN cache purge that re-caches on next request, a
local config-entry delete with a `.bak` policy), not only irreversible ones.
the `is_destructive` operator's value follows the spec:

- `irreversible` (default) — delete/cancel of remote state with no built-in
  recovery; the prompt must block and `--yes` is the only bypass.
- `recoverable` — the operation can be retried/restored; the spec may ship
  `--dry-run` instead of a prompt, in which case the test set asserts
  `--dry-run` produces no effect and the operation is replayable.

record the reversibility in the extraction-notes appendix when the choice is
ambiguous (see `## extraction`). the destructive-safeguards floor item
requires *some* safeguard — prompt or `--dry-run` per reversibility, not
silence; `destructive: true` with this rule unsatisfied is a fail-closed
floor failure (an extraction evaluation result). confirmation prompts compose
several behaviors at once — blocking input, destructive intent, exit code,
prompt stream — hence the densest operator set in this domain.

### pagination

inclusion: any `commands.*.*.paginated: true` (internal-only paging is NOT
this group)

```yaml
- fields: ["commands.*.*.paginated"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} supports an --all flag that follows pagination links until
    exhausted; without --all it returns the first page.
  operators:
    - produces: "{output.default_pipe}"
  mechanical:
    - name: "{group} {cmd} accepts --all flag"
      command: "./{name} {group} {cmd} --help"
      expect: { stdout_contains: "--all" }
```

policy note: a client that auto-follows pages with no user-facing flag (the
a prior cli-tool trial case) does not declare `paginated: true` — the rule won't fire and the
spec stays honest; capture the auto-follow in `## patterns` prose. with the
api group in scope, `--all` composes with the upstream pagination contract;
record per-command overrides (page size, cursor name) in patterns.

### interactive

inclusion: any `commands.*.*.interactive: true`

```yaml
- fields: ["commands.*.*.interactive"]
  for_each: command
  category: functional
  intent: >
    {group} {cmd} prompts for missing values when stdout is a TTY; off-TTY
    (piped, redirected, or agent mode) it reads required values from flags or
    environment without prompting, and a missing required value produces a
    clear error and non-zero exit.
  operators:
    - blocks_on: stdin
    - exits_with: 1
```

policy note: `blocks_on(stdin)` here closes the namectl-v2 stdin-blocking
gap; composes with the output group at the agent-mode boundary — when
`output.agent_envelope` is in scope, interactive prompts are suppressed.

### sandbox

inclusion: spec declares `api.sandbox_url`

```yaml
- fields: ["api.sandbox_url"]
  category: functional
  intent: >
    a global --sandbox flag, exposed in --help, switches every API-calling
    command from {api.base_url} to {api.sandbox_url}, with no environment
    leakage across processes.
  operators:
    - requires_auth: "{api.auth}"
```

policy note: composes with the api group (`--sandbox` selects
`api.sandbox_url` as the resolved base URL); `api.sandbox_url: null` and an
omitted field both mean the rule does not fire.

### output

inclusion: spec has `## output`

```yaml
# format defaults (TTY vs pipe)

- fields: ["output.default_tty", "output.default_pipe"]
  category: functional
  intent: >
    stdout on a TTY defaults to {output.default_tty}; piped/redirected stdout
    defaults to {output.default_pipe}; --output overrides both; detection
    happens before any output is written.
  operators:
    - produces: "{output.default_pipe}"
    - writes_to: stdout

# agent envelope

- fields: ["output.agent_envelope"]
  category: functional
  intent: >
    when agent mode is detected (per the spec's agent.detect rules), output
    is wrapped in the structured envelope — top-level status, data, errors,
    exit_code — interactive prompts are suppressed, and missing values
    produce a structured error rather than a TTY prompt.
  operators:
    - produces: json
    - writes_to: stdout

# json output validity

- fields: ["output.formats[json]"]
  category: functional
  intent: >
    --output json emits valid, complete, parseable JSON to stdout
    representing the same data as the default output.
  operators:
    - produces: json
    - writes_to: stdout
  mechanical:
    - name: "json output is valid JSON"
      command: "./{name} version --output json"
      expect: { exit_code: 0, stdout_is_json: true }

# all declared formats produce valid output

- fields: ["output.formats"]
  category: functional
  intent: >
    every format declared in output.formats ({output.formats}) is selectable
    via --output and produces valid, well-formed output (yaml parseable,
    table aligned and non-empty, wide with all wide columns; json has its own
    rule); --output with an undeclared value errors out clearly.
  operators:
    - exits_with: 1   # for the undeclared-format negative path
```

policy notes:

- `writes_to(stdout)` on every output-emitting rule is load-bearing for the
  split-stream gap (a real extraction case): diagnostic text or error envelopes
  bleeding onto stdout corrupt machine parsers. intents whose prose describes
  stderr-only output (Error/Hint lines) get `writes_to(stderr)`.
- the json-validity mechanical assumes a working build and a `version`
  subcommand — both from the base group.

### config

inclusion: spec has `## config`

```yaml
- fields: ["config.dir", "config.format"]
  category: functional
  intent: >
    configuration is read from {config.dir} in {config.format} format; a
    missing config file does not crash — defaults apply and credentials fall
    through to the next source in the credential chain; first write creates
    the directory with restrictive permissions (0700 on POSIX).
```

policy notes:

- composes with the api group: a missing config file must not block
  credential resolution when a flag or env var carries the secret (couples to
  `api.fields` and the auth scheme).
- `config.multi_project: true` adds add/remove/list/use/current subcommands
  under the `config` group without changing this rule's intent; multi-project
  nuances live in `## patterns` prose.
- composes with the api group's secret-masking hardening rule: when both
  fire, `config list` must mask credentials.

## extraction

> authoring-only: this section is stripped from build bundles. describe-stage
> runs read it; builders see `## floor` and `## rules`.

extraction is lossy and heuristic: capture observable behavior, not
implementation, and record uncertainty in the spec's `## extraction-notes`
appendix rather than guessing into the spec. when this guidance and
`## rules` disagree about which fields exist, `## rules` governs.

### is this a cli-tool?

signals it is: an entry point that registers subcommands (Go+Cobra
`rootCmd.AddCommand`, Rust+clap, Python+click/argparse, Node+commander) and
exits per invocation; it wraps a REST API, or reads/writes local
files/config, from the shell; output is shaped for a terminal and/or a pipe
(TTY vs JSON).

signals it is NOT (correct the auto-detection if you see these): it stays
running and listens on a port → `service`; it speaks JSON-RPC over stdio/SSE
and exposes tools/resources → `mcp-server`; it's a TUI, a shell script, or a
library with no command surface → out of domain.

### what to read first

- the entry point and command registration tree (the whole `commands` surface)
- the HTTP client / request middleware (auth scheme, base url, headers)
- config loading (dir, format, credential chain, file permissions)
- output formatting (TTY vs pipe detection, format flags, any agent envelope)
- the error/exit-code mapping (often a central `ExitCode()` or error switch)
- the dependency manifest + lockfile (go.sum, Cargo.lock, package-lock.json)
- existing tests — the strongest evidence of intended behavior

### section-by-section map

`# name`, `## stack`, `## config`, `## output`, `## exit_codes`,
`## commands` are required; `## api`, `## agent` appear when present;
`## patterns` / `## distribution` are the prose escape hatch (LLM context, no
fields).

| spec section / field | look for in code | notes |
|---|---|---|
| `# {name}` + description | binary/module name, README one-liner | one sentence on what it does |
| `## stack` language/framework | imports, go.mod/Cargo.toml/package.json | behavior-relevant only |
| `stack.build` / `test` / `lint` | Makefile targets, scripts | the declared commands, verbatim (only `build` fires a rule; test/lint are context) |
| `## api` base_url / auth / fields / pagination | HTTP client construction, auth header builder, env/flag names | record the exact scheme and credential names |
| `## config` dir / format / credential_chain | config loader, the order it tries flags→env→file→prompt | record the chain order; note file permissions (0600/0700) |
| `## output` formats / default_tty / default_pipe / agent_envelope | the formatter, isatty checks, `--output` flag, any envelope struct | only list formats actually wired |
| `## exit_codes` | the central error→code mapping | capture the ACTUAL numbers, even if non-standard (see deviations) |
| `## commands` `### group > cmd` | the command tree | `- method`/`- path` for API commands; `- args`, `- flags`; mark `destructive: true`, `paginated: true`, `interactive: true` from the handler's behavior |

heading nesting maps to dotted paths: `### group > cmd` becomes
`commands.group.cmd`; a bare `### version` is recorded under the synthetic
root group (`commands._root.version`, annotated `synthetic_root: true` — the
binding statement in `## rules`); a deeper `### group > sub > cmd` is
captured at its true depth (`commands.group.sub.cmd`) and surfaces as a
recorded non-firing inventory rather than being silently flattened.

### behaviors that select rule groups

note which rule groups the tool actually exercises — firing is driven by the
spec's structured fields alone (inclusion model: `common.md`):

- **auth** — http_basic / bearer / api_key_header / jwt_rs256 /
  service_account (read the request middleware; record the exact scheme and
  credential names)
- **pagination** — only if a user-facing `--all`/page flag exists
  (internal-only paging is NOT this group; see deviations)
- **destructive** — commands that delete/cancel/remove. note reversibility:
  an irreversible delete/cancel is higher-risk than a recoverable op (a CDN
  cache purge, or removing a local config entry). mark both destructive, but
  record the reversibility and any `--dry-run`/`--yes` in notes — it shapes
  how strongly the missing-confirmation gap matters
- **interactive** — TTY prompts via isatty
- **agent-mode** — env/parent detection + an output envelope
- **multi-project config** — config add/use/current subcommands

### common deviations to flag in extraction-notes

these recur in real CLIs (grounded in the round3 ddx extraction). record each
in the spec's `## extraction-notes` appendix so the lossy/normative parts are
visible:

- **non-standard exit codes.** the rules bind exit 1 to unknown-command, exit
  2 to api/network error, exit 3 to auth failure (the reference namectl spec
  names these user/api/auth — those names are not in the rules). real tools
  differ: ddx used 1=generic, 2=auth (401/403), 4=not-found, and had no exit
  3. capture the actual mapping; note which exit-code rules therefore do not
  fire (e.g. `exit_codes.3` absent).
- **command depth.** real trees include depth-1 commands (a bare `version`)
  and depth-3 trees (e.g. ddx `error-tracking > issues > search`). binding is
  depth-2 (stated once in `## rules`): depth-1 commands ride the synthetic
  root-group annotation so the per-command rules fire; depth-3 subtrees stay
  at their true depth in the spec and land in the recorded non-firing
  inventory. note a grouping node that is *also* a runnable command (the
  leaf binding treats it as a group).
- **destructive commands with no confirmation (real_world_gap).** a command
  may be destructive yet ship no prompt — ddx had all four (monitors delete,
  notebooks delete, downtimes cancel, config remove) with no confirmation.
  decide with the user: capture actual behavior + flag the gap, or encode the
  required confirmation behavior and note the code doesn't meet it yet. never
  silently invent the prompt.
- **internal-only pagination.** the client may page under the hood with no
  `--all` flag — the `paginated` rule should NOT fire. note it.
- **absent agent envelope / sandbox url.** if there's no envelope or no
  `sandbox_url`, those rules don't fire. note their absence rather than
  inventing.
- **output formats narrower than they look.** list only formats actually
  selectable (ddx: json+table only, no yaml/wide).
- **split output streams.** a tool may write machine output (structured JSON,
  including a structured error object) to stdout while writing human text and
  hint lines to stderr. the split is load-bearing for pipe/agent consumers
  but maps to no single field — capture it in `## patterns` prose and note it
  alongside the exit-code/output behavior.

### non-firing rules

it is normal for many cli-tool rules not to fire — especially for local-only
tools (no `api`, so no auth/exit-3/sandbox/HTTP-wiring intents). the rule set
was built for API wrappers; early rounds noted coverage drops for local
tools. record the non-firing rules and why (absent field, unsupported shape)
— a non-firing rule is information, not a defect.

### coverage check (before finishing)

- does every `- key: value` field in the spec map to behavior observable in
  the source or tests? if not, move it to `## patterns` prose or drop it.
- did you capture the full command tree, or silently truncate a large one? a
  builder with only this spec rebuilds only what the spec lists.
- did you check the dependency manifest/lockfile? pinned exact versions + a
  committed lockfile satisfy the dependency-pinning floor item (floor-only —
  no spec field; note the state, as the round3 ddx extraction did with its
  go.sum check).
- are all deviations and non-firing rules recorded in the
  `## extraction-notes` appendix?
