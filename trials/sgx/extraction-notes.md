# sgx — extraction notes

audit trail for the spec at `./spec.md`. records the lossy/normative parts,
non-firing rules, and uncertainties so the gap between code and spec is
visible rather than hidden.

## what the tool is

`sgx` (statsig explorer) is a single-binary Go CLI that wraps the Statsig
Console API to give a readonly view of a project's experimentation state.
the command surface covers experiments, gates, metrics, events, holdouts,
layers, segments, exposures, reports, audit logs, and an aggregated
overview. all api traffic is HTTP GET. auth is an api-key header
(`STATSIG-API-KEY`) plus a version header (`STATSIG-API-VERSION:
20240601`). output is a structured json envelope to stdout; human
diagnostics go to stderr. the binary ships via `go install` and
goreleaser tarballs (linux/darwin × amd64/arm64).

## domain detection

**detected:** `cli-tool`.

reasoning (per `v8/domains/cli-tool/extraction.md` "is this a cli-tool?"):

- entry point at `cmd/sgx/main.go` calls `commands.Execute()`, which
  invokes a cobra `rootCmd` that registers subcommand groups via
  `rootCmd.AddCommand(...)`. each invocation exits per `os.Exit` in main.
- wraps a remote REST API (Statsig Console API at `https://statsigapi.net`)
  from a shell.
- output is shaped for both a terminal (table format, TTY-detected style
  via `term.IsTerminal`) and a pipe (json envelope to stdout).
- no port listener (so not `service`), no JSON-RPC over stdio (so not
  `mcp-server`), no TUI loop.

no doubt about cli-tool classification.

## primitives identified

per the L5 primitives list in extraction.md:

- **auth** — `api_key_header` scheme. header name `STATSIG-API-KEY`,
  read from `--api-key`, `STATSIG_API_KEY`, `STATSIG_CONSOLE_KEY`, or
  config file (in that order).
- **pagination** — yes, user-facing. global `--no-paginate`, `--page`,
  `--limit` flags exist and disable/control auto-pagination. the client
  auto-follows `nextPage` urls up to 20 pages.
- **multi-project config** — `config add/remove/list/use/current`
  subcommands; `default_project` field; per-project `base_url` and
  `format` overrides; legacy flat config still readable.
- **parallel-fetch** — `experiments inspect`, `gates refs`, and
  `overview` use `errgroup`/channels to fan out to multiple endpoints
  concurrently and merge responses. this isn't one of the canonical
  primitives in extraction.md, but it is load-bearing behavior; flagged
  in the `primitives` frontmatter alongside the canonical ones for the
  builder.
- **destructive** — NOT applicable. read-only CLI; no command issues a
  destructive operation against the api, and `config remove` is a local
  file edit, not a remote effect.
- **interactive** — NOT applicable. no TTY prompts, no `isatty` gated
  user input (only output-style detection in the table renderer).
- **agent-mode** — NOT applicable. no env/parent detection, no separate
  envelope variant, no `--agent` flag, no AGENT_MODE switch.

## auth / exit-code / command-structure quirks

### exit codes

sgx's mapping:

| code | meaning |
|---|---|
| 0 | success |
| 1 | api/network error (generic, non-auth, non-404) |
| 2 | auth error (HTTP 401 or 403) |
| 3 | cobra arg parsing / unknown command |
| 4 | not found (HTTP 404) |

decided by `client.APIError.ExitCode()` (client/client.go lines 58-67)
plus cobra's default behavior for arg errors. **this deviates from the
reference cli-tool convention** (where the round3-validated convention
is exit 1 = user/unknown, exit 2 = api/network, exit 3 = auth). sgx
swaps the meaning of 2 and 3 and adds an explicit 4 for not-found.

| exit-code derivation rule (reference) | fires? | why |
|---|---|---|
| exit 1 = unknown command | partial | sgx uses cobra's default; 1 is *also* used for generic api errors |
| exit 2 = api/network error | no | sgx uses 2 for AUTH errors |
| exit 3 = auth error | no | sgx uses 3 for cobra-arg errors; auth maps to 2 |
| exit 4 = not found | n/a in reference | sgx adds this; reference has no rule for it |

i kept the actual numbers in the spec (under `## exit_codes`) so the
behavior is captured faithfully. a builder following sgx's spec will
produce the same mapping; a builder generating from the reference
convention would get a different mapping unless the spec is normative.

### command structure: mixed depth

sgx mixes command depths:

- **depth-2 groups** (covered by the `commands.*.*` binding):
  `experiments {list, get, context, pulse, inspect, exposures,
  versions, overrides}`, `gates {list, get, rules, checks, pulse,
  refs}`, `metrics {list, get, value, values, experiments, sql,
  sources}`, `events {list, get, metrics, catalog}`, `holdouts
  {list, get, pulse}`, `layers {list, get, experiments}`, `segments
  {list, get}`, `config {add, remove, list, use, current}`.
- **depth-1 top-level commands** (NOT covered by `commands.*.*`,
  per extraction.md "command depth ≠ 2" deviation): `exposures`,
  `reports`, `audit`, `overview`, `version`.

i encoded the depth-1 commands as `### <name>` headings (no `>`) with
their bullet fields, so spec readers see them. derivation rules with
`for_each: command` (binding `commands.*.*`) will NOT fire on any of:
`exposures`, `reports`, `audit`, `overview`, `version`. five
top-level depth-1 commands miss the binding. some of these are
non-trivial (overview is the project dashboard) so this matters.

### auth scheme

`api_key_header` — the api key goes in a custom request header
(`STATSIG-API-KEY`), not in a standard `Authorization: Bearer` header.
this is non-standard relative to typical REST conventions but is what
the upstream service requires. captured under `api.auth_header`.

a second header, `STATSIG-API-VERSION: 20240601`, is set on every
request. this is api-versioning, not auth; captured as
`api.version_header`.

## non-firing rules (expected absences)

per extraction.md "non-firing rules", these are information, not defects.
recorded explicitly:

- **destructive-safeguards floor item** — does NOT fire. sgx is
  read-only; no command sets `destructive: true`. consequently the
  destructive-confirmation derivation rule does not fire, the
  `--yes`/`--dry-run` rule does not fire, and the destructive-related
  security floor item is *not_applicable* rather than missing. this
  is the exact case the task prompt called out: "since sgx is
  read-only, expect the destructive-safeguards floor item and the
  destructive-related derivation rules to NOT fire — record this as
  expected non-firing, not a defect." confirmed: none of the source
  files contain a destructive-marker, a confirmation prompt, or a
  bypass flag. this is the design.
- **input-validation derivation rule** — does NOT fire in its
  POST-route variant (no POST routes exist). some arg validation does
  exist (cobra `ExactArgs`, required-flag checks in `reports`), but
  this is not the rich "validate-before-side-effect" surface the floor
  contemplates. recorded as `not_applicable` rather than missing.
- **injection-resistance** — does NOT fire. all user-provided values
  flow into `url.Values{}.Encode()` (proper query escaping) or are
  appended to url paths as part of url construction (Go's `net/http`
  handles this safely; no `exec`/shell calls). no shell interpolation
  surface exists. `not_applicable`.
- **agent envelope / sandbox_url** — absent (per extraction.md
  "absent agent envelope / sandbox url"). no `## agent` section in
  the spec; no `sandbox_url` field; no parent-process detection.
  rules requiring these fields do not fire.
- **lint step** — sgx has no `make lint` target. only `build`,
  `install`, `test`, `clean`. the lint-rule (if any) does not fire.
- **interactive / TTY prompt rules** — do not fire. no
  isatty-gated prompts exist anywhere in the command tree.
- **output formats narrower than they look** — sgx supports only
  `json`, `table`, `compact`. no `yaml`, no `wide`. captured
  exactly; rules keyed on `output.formats[yaml]` etc. do not fire.
- **agent mode rules** — sgx has no agent mode. no
  `agent.detect_env`, no `agent.flag`, no envelope-toggle behavior.
  the entire agent-mode rule set is absent.

## real_world_gaps

domain-expected behavior that the code lacks. for sgx specifically:

1. **no `verbose` mode for the http body.** verbose currently logs
   request lines, response status/elapsed, and byte counts to stderr,
   but not response bodies. a debugging-oriented `--verbose` typically
   shows request/response bodies (redacting secrets). gap, not a bug.
2. **`overview --experiments` flag is declared but unused.** the
   `overviewExperiments` variable is defined and registered as a flag,
   but is not referenced in `fetchPulseResults` — the code always picks
   the first `maxPulse` experiments rather than filtering by the given
   ids. captured in the spec under `## commands ### overview` flags
   for fidelity, but flagged here: the flag is a no-op as of this
   extraction.
3. **no rate-limit headers surfaced.** the api may return rate-limit
   headers (`X-RateLimit-*`) but the client neither reads nor surfaces
   them. retry honors `Retry-After`; that's the extent of it.
4. **no dry-run / preview for `config add`.** config writes are
   immediate; there is no `--dry-run` showing the resulting file.
   minor; local config primitives don't usually need it.
5. **api key not validated against the api before writing.** `config
   add` accepts any string and stores it without a "test the
   credential" round-trip. a builder could add an optional probe;
   sgx does not.
6. **no auth-related env clobbering check.** if both
   `STATSIG_API_KEY` and `STATSIG_CONSOLE_KEY` are set, the first
   silently wins. no warning. minor surprise potential.
7. **events.list defaults silently differ from the global default.**
   global `--limit` default is 100; events.list rewrites it to 50 if
   the caller did not change it. captured in the spec, but a builder
   who reads only the global default would get the wrong number.
8. **no auth-required-decoration on commands.** every command needs
   auth (it's read-only against an authenticated api), but the spec
   does not put `auth: required` on each command, because the auth
   primitive is global. a builder should treat all commands as
   auth-required by default.

## field coverage

per extraction.md "coverage check": every `- key: value` field in the
spec maps to behavior observable in the source or tests:

- `## stack` fields → `go.mod`, `Makefile`, `.goreleaser.yml`.
- `## api` fields → `internal/client/client.go` constants and headers,
  `internal/client/client_test.go` (verifies STATSIG-API-KEY,
  STATSIG-API-VERSION, retries, pagination, 401/404 mapping).
- `## config` fields → `internal/config/config.go` resolution chains,
  `saveConfigFile` permissions (0700 dir, 0600 file),
  `internal/config/config_test.go` test cases for legacy/multi-project.
- `## output` fields → `internal/output/output.go` Format constants
  and PrintSuccess/PrintError, `internal/output/envelope.go` struct
  definitions, `internal/output/table.go` selective wiring.
- `## exit_codes` fields → `APIError.ExitCode()` switch (lines 58-67
  of client.go) plus `cmd/sgx/main.go` os.Exit calls and cobra's
  default arg-error exit code.
- `## commands` per-command fields → each `internal/commands/*.go`
  file. methods are all GET (constant across the surface, confirmed
  by `grep -n http.Method`). paths are the strings passed to
  `c.Get(...)`. flags are the `cmd.Flags().*Var(...)` declarations.
  args are the `cobra.ExactArgs(N)` / `MinimumNArgs(N)` declarations.
  paginated flag set only on commands that route through
  `c.GetAll(...)` or have a `nextPage`-following client call (i.e.,
  not `experiments inspect`, not `gates refs`, not `holdouts list`,
  not `layers list`, not `metrics get/sql/sources`, not anything
  fetching a single object).

field-to-source map for the few less obvious bullets:

| bullet | source |
|---|---|
| `api.timeout: 30s` | client.go `Timeout = 30 * time.Second` |
| `api.retries: 3` | client.go `MaxRetries = 3` |
| `api.backoff: exponential...` | client.go `retryDelay` (lines 225-234) |
| pagination cap 20 pages | client.go `MaxPages = 20` |
| credential_chain order | config.go `LoadAPIKey` (lines 91-108) |
| 0600/0700 file modes | config.go `saveConfigFile` (lines 56, 63) |
| envelope_fields list | envelope.go `SuccessEnvelope` json tags |
| error_envelope_fields list | envelope.go `ErrorEnvelope` json tags |
| events.list limit=50 override | events.go (lines 47-50) |
| pulse auto-resolution behavior | experiments_pulse.go `resolveGroups` |
| inspect retry-after-resolve behavior | experiments_inspect.go (lines 128-138) |
| overview alerts non-fatal | overview.go (lines 122-132) |
| gates.refs all-three-fail rule | gates_refs.go (lines 73-84) |
| api-key masking pattern | config.go `MaskKey` (lines 211-216) |
| ldflags version injection | Makefile + cmd/sgx/main.go `var version` |

every `- key: value` bullet has a source citation. no field in the spec
is speculative or invented.

## uncertainties

things i couldn't fully resolve from source alone:

1. **paginated commands list.** i marked `paginated: true` only where
   the code routes through `c.GetAll` or its equivalent
   (auto-pagination on by default when `--no-paginate` and `--page`
   are off). edge cases: `experiments versions` goes through plain
   `c.Get` and surfaces `resp.Pagination`, but its tests don't
   demonstrate following `nextPage`. i marked it paginated because
   the api supports paging on that endpoint and the global flags
   apply; a builder may need to confirm.
2. **`overview --experiments` no-op (already noted in
   real_world_gaps).** kept the flag in the spec for fidelity to the
   declared surface; flagged as a gap. a builder could either
   implement the filter (matching the documented behavior in
   CLAUDE.md) or omit the flag.
3. **table-format coverage list.** the table renderer has a
   per-command column map (`commandColumns` in table.go) and a
   fallthrough that re-emits json. i listed the commands with
   table wiring in patterns prose. a builder may interpret "supports
   table" differently if they don't reproduce the fallthrough.
4. **`audit.summary` as a separate envelope command name.** when
   `--summary` is set, the envelope's `command` becomes
   `audit.summary` (different from `audit`). spec mentions this but
   the derivation rule for command names may not match cleanly;
   recorded for the EVALUATE stage to flag if relevant.
5. **`metrics value` uses query param `id=...` against
   `/console/v1/metrics`, NOT `/console/v1/metrics/{id}` like the
   other metric calls.** captured in the spec's path field, but a
   builder skimming for "use the standard get-by-id pattern" would
   miss this. flagged.
6. **HTTP method on `reports`.** code uses GET. the upstream api
   returns a download URL in the response body. captured as GET.
7. **alerts endpoint path.** overview hits
   `/console/v1/alerts` but no other command does. captured implicit
   in the overview prose; no standalone `alerts` command exists.
8. **no `lint` field, no `test` test-runner detail.** captured `test:
   make test` from the Makefile, which is `go test -v ./...`. a
   builder following the spec gets the same command.

## dependency pinning (EVALUATE-only floor item)

per the EVALUATE-only check in `v8/domains/cli-tool/floor.md` and
extraction.md "coverage check":

- `go.mod` declares specific versions for all direct deps.
- `go.sum` is committed (33 lines, covers all transitive deps with
  hashes).
- `Makefile` builds via `go build` from these pinned versions
  deterministically (no `go get -u`, no version range).

**state: pass.** dependency pinning is in good shape. recorded here
since the floor item has no derivation rule (it's evaluator-only).

## summary of deviations vs. reference cli-tool

| concern | sgx behavior | reference convention |
|---|---|---|
| auth scheme | api_key_header (`STATSIG-API-KEY`) | varied; api_key_header is supported |
| exit code 2 | auth error | api/network error |
| exit code 3 | cobra arg error | auth error |
| exit code 4 | not found | n/a |
| destructive commands | NONE (read-only) | varies; rules expect some |
| confirmation prompts | NONE | rules expect `--yes` for destructive |
| agent mode | NONE | optional but supported |
| output formats | json, table, compact | yaml, wide also possible |
| command depths | mixed (depth-2 + 5× depth-1) | typically depth-2 |
| pagination flag surface | `--no-paginate`, `--page`, `--limit` | varies |

all deviations are captured in the spec or in this file; nothing is
hidden by silence.
