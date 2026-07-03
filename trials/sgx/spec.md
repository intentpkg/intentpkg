---
domain: cli-tool
primitives: [auth, pagination, multi-project-config, parallel-fetch]
name: sgx
description: readonly cli for the statsig console api — inspects experiments, gates, metrics, events, holdouts, layers, segments, and exposures
maturity: draft
license: ISL
---

# sgx

readonly cli for the statsig console api. inspects experiments, gates, metrics, events, holdouts, layers, segments, and exposures. emits a structured json envelope to stdout; diagnostics to stderr.

sgx is intentionally read-only: every command issues HTTP GET against the
statsig console api. it has no write/delete commands, so the destructive
primitive does not apply. the cli wraps a remote api with api-key header auth
and exists to give engineers, data scientists, and agent processes a clean
machine-readable view of a statsig project's experimentation state.

## stack
- language: go
- framework: cobra
- module: example.com/sgx
- go_version: 1.25+
- build: make build
- install: make install
- test: make test
- release: goreleaser (linux/darwin, amd64/arm64)

## api
- name: Statsig Console API
- base_url: https://statsigapi.net
- version: 20240601
- auth: api_key_header
- auth_header: STATSIG-API-KEY
- version_header: STATSIG-API-VERSION
- fields: api_key (STATSIG-API-KEY)
- pagination: page (page, limit; default limit 100, max 100; auto-follows `nextPage` field)
- timeout: 30s per request
- retries: 3 on 429 or network error
- backoff: exponential (1s, 2s, 4s) + 0-500ms jitter; honors Retry-After header

every request sets `STATSIG-API-KEY: <key>`, `STATSIG-API-VERSION: 20240601`,
and `Content-Type: application/json`. requests are GET-only. the client uses a
shared `http.Client` with a 30s per-request timeout and retries up to 3 times
on 429 Too Many Requests or transport-level errors. backoff is exponential
base-2 seconds plus 0-500ms jitter; if the server returns `Retry-After` with
an integer seconds value, that value supersedes the backoff. pagination
auto-follows the `nextPage` url field returned by the api up to a hard cap of
20 pages; arrays are merged into a single `data` array in the envelope.

## config
- dir: ~/.config/sgx
- file: config.json
- format: json
- multi_project: true
- credential_chain: flag, env (STATSIG_API_KEY), env (STATSIG_CONSOLE_KEY), config_file
- file_permissions: 0600 (file), 0700 (dir)
- base_url_chain: flag, env (SGX_BASE_URL), project config, default
- format_chain: flag, env (SGX_FORMAT), project config, default

the credential resolution is first-non-empty: `--api-key` flag, then
`STATSIG_API_KEY`, then `STATSIG_CONSOLE_KEY`, then the active project's
`api_key` field in `~/.config/sgx/config.json`. the active project is chosen
by `--project` flag, falling back to the file's `default_project`, falling
back to legacy flat-config `api_key`. base_url and format follow analogous
chains (without the legacy-env-second-name step).

multi-project config supports per-project `base_url` and `format` overrides.
adding the first project sets it as the default; removing the default
reassigns to an arbitrary remaining project. legacy flat config
(`{"api_key": "..."}`) is still readable. when a project's api key is
displayed (`sgx config list`), it is masked as `<first8>***<last4>` for keys
longer than 10 characters, else `***`.

## output
- formats: json, table, compact
- default_tty: json
- default_pipe: json
- envelope: true
- envelope_fields: ok, command, args, data, pagination
- error_envelope_fields: ok, command, error, status_code
- stdout: structured json envelope (or table render)
- stderr: human diagnostics, verbose request/response traces, tips, error messages

every successful command writes a `SuccessEnvelope` json object to stdout:
`{ "ok": true, "command": "<dotted.command.name>", "args": {...}, "data": ...,
"pagination": ... }`. on error, an `ErrorEnvelope` is written to stdout
instead: `{ "ok": false, "command": "...", "error": "...", "status_code": N }`.
the human-readable `Error: ...` line and `Hint: ...` (when present) go to
stderr. table format is only wired for a subset of commands (see patterns).
in compact format, json is emitted on a single line without indentation;
in default and table format, json is indented two spaces.

the `ok` field is always present and is the primary success/failure signal
for downstream pipe consumers and agents. the dotted `command` field
(`experiments.list`, `gates.refs`, `audit.summary`, etc.) names the
operation produced the envelope, so consumers can route on it.

## exit_codes
- 0: success
- 1: api/network error (generic, non-auth, non-404)
- 2: auth error (HTTP 401 or 403)
- 3: cobra arg parsing / unknown command (default cobra behavior)
- 4: not found (HTTP 404)

exit codes are decided by `APIError.ExitCode()`: 401/403 → 2, 404 → 4, all
other non-2xx → 1. non-APIError errors (config load, unknown command, bad
flags) fall through to cobra's default mapping. there is no explicit "auth
error" exit code 3 — that slot is taken by cobra's arg parser. this differs
from the reference cli-tool convention (3 = auth) — sgx uses 2 = auth and
4 = not-found.

## commands

### experiments > list
- method: GET
- path: /console/v1/experiments
- paginated: true
- flags: --status, --tags, --team, --stale, --type, --created-after, --created-before, --creator, --owner, --since

`--owner` and `--since` are client-side filters applied after fetch:
`--owner` does case-insensitive substring match against `creatorName` and
`creatorEmail`; `--since` keeps experiments whose `lastModifiedTime` or
`createdTime` is on/after the given date (YYYY-MM-DD). all other filters
are forwarded as query parameters to the api.

### experiments > get
- method: GET
- path: /console/v1/experiments/{id}
- args: id (required)

### experiments > context
- method: GET
- path: /console/v1/experiments/{id}/context
- args: id (required)

### experiments > pulse
- method: GET
- path: /console/v1/experiments/{id}/pulse_results
- args: id (required)
- flags: --cuped (default true), --no-cuped, --confidence (default 95), --date, --bonferroni-variant, --bonferroni-metric, --bonferroni-weight, --bh-metric, --bh-variant, --control, --test

statistical pulse for an experiment. when `--control` or `--test` are
omitted, the cli first GETs `/console/v1/experiments/{id}` and auto-resolves
groups: control is the api's `controlGroupID`; test is the first non-control
group. if there are multiple test groups, the first is selected and a
warning is printed to stderr naming all candidates. all multiple-testing
flags (bonferroni/benjamini-hochberg) translate to dedicated query params.

### experiments > inspect
- method: GET (six parallel requests)
- args: id (required)

fetches six endpoints in parallel via `errgroup`: experiment config (fatal
if it fails), `pulse_results` with cuped=true and confidence=95
(non-fatal), `cumulative_exposures`, `context`, `overrides`, and `versions`
(all non-fatal). the merged response is a single json object with keys
`experiment`, `pulse`, `exposures`, `context`, `overrides`, `versions`;
absent sections are emitted as json `null`. if the initial pulse fetch
fails (typically because groups were unresolved), the command retries pulse
once after auto-resolving groups via the resolveGroups path.

### experiments > exposures
- method: GET
- path: /console/v1/experiments/{id}/cumulative_exposures
- args: id (required)

### experiments > versions
- method: GET
- path: /console/v1/experiments/{id}/versions
- paginated: true
- args: id (required)

### experiments > overrides
- method: GET
- path: /console/v1/experiments/{id}/overrides
- args: id (required)

### gates > list
- method: GET
- path: /console/v1/gates
- paginated: true
- flags: --type, --type-reason, --tags, --id-type, --include-archived

### gates > get
- method: GET
- path: /console/v1/gates/{id}
- args: id (required)

### gates > rules
- method: GET
- path: /console/v1/gates/{id}/rules
- args: id (required)

### gates > checks
- method: GET
- path: /console/v1/gates/{id}/checks
- args: id (required)

### gates > pulse
- method: GET
- path: /console/v1/gates/{gate-id}/rules/{rule-id}/pulse_results
- args: gate-id (required), rule-id (required)
- flags: --no-cuped, --confidence (default 95)

### gates > refs
- method: GET (three parallel requests)
- args: id (required)

merges three references endpoints into one envelope: GET
`/console/v1/gates/{id}/experiment_references`, GET
`/console/v1/gates/{id}/gate_references`, GET
`/console/v1/gates/{id}/dynamic_config_references`. result keys are
`experiments`, `gates`, `dynamic_configs`; absent sections become `[]`.
the command only fails if all three subrequests fail.

### metrics > list
- method: GET
- path: /console/v1/metrics/list
- paginated: true
- flags: --tags, --show-hidden

### metrics > get
- method: GET
- path: /console/v1/metrics/{id}
- args: id (required, format `<name>::<type>` e.g. `add_to_cart::event_count`)

### metrics > value
- method: GET
- path: /console/v1/metrics
- args: id (required)
- flags: --date

returns the value of a single metric identified by the `id` query param,
optionally on a given date (YYYY-MM-DD).

### metrics > values
- method: GET
- path: /console/v1/metrics/values
- paginated: true
- flags: --date, --name, --type

### metrics > experiments
- method: GET
- path: /console/v1/metrics/{id}/experiments
- args: id (required)

### metrics > sql
- method: GET
- path: /console/v1/metrics/{id}/sql
- args: id (required)

### metrics > sources
- method: GET
- path: /console/v1/metrics/metric_source/list

### events > list
- method: GET
- path: /console/v1/events
- flags: --since, --until, --limit

`events list` defaults to limit=50 (overriding the global default of 100)
and explicitly does NOT auto-paginate. `--since` / `--until` are
client-side YYYY-MM-DD filters on each event's `date` field; events
missing a date pass the filter.

### events > get
- method: GET
- path: /console/v1/events/{name}
- args: name (required)

### events > metrics
- method: GET
- path: /console/v1/events/{name}/metrics
- args: name (required)

### events > catalog
- method: GET (paginated fetch of /console/v1/events)
- flags: (global --format)

derived view: fetches all events (auto-paginated, limit=100), groups by
`name`, sums `count` per name, and emits an array of
`{name, total_count, entries}` sorted by total_count descending.

### holdouts > list
- method: GET
- path: /console/v1/holdouts

does not auto-paginate (single GET only).

### holdouts > get
- method: GET
- path: /console/v1/holdouts/{id}
- args: id (required)

### holdouts > pulse
- method: GET
- path: /console/v1/holdouts/{id}/pulse_results
- args: id (required)
- flags: --no-cuped, --confidence (default 95)

### layers > list
- method: GET
- path: /console/v1/layers

does not auto-paginate (single GET only).

### layers > get
- method: GET
- path: /console/v1/layers/{id}
- args: id (required)

### layers > experiments
- method: GET
- path: /console/v1/layers/{id}/experiments
- args: id (required)

### segments > list
- method: GET
- path: /console/v1/segments
- paginated: true

### segments > get
- method: GET
- path: /console/v1/segments/{id}
- args: id (required)

### exposures
- method: GET
- path: /console/v1/exposure_count
- flags: --experiments, --gates, --configs

note: this is a depth-1 top-level command (no subcommand). without any
filter flags, prints a stderr tip suggesting `--experiments`, `--gates`,
or `--configs`, then returns global exposure counts.

### reports
- method: GET
- path: /console/v1/reports
- flags: --type (required: first_exposures, pulse_daily, topline_impact_daily), --date (required: YYYY-MM-DD)

note: this is a depth-1 top-level command (no subcommand). returns a
download url for the requested bulk report. both `--type` and `--date`
are required; missing either causes an error before any api call.

### audit
- method: GET
- path: /console/v1/audit_logs
- paginated: true
- flags: --action, --start-date, --end-date, --sort, --order, --summary

note: this is a depth-1 top-level command (no subcommand). when
`--summary` is set, the command auto-paginates the audit log, then
post-processes the results into a per-day, per-user, per-action breakdown
sorted by date descending and emitted under command name `audit.summary`.
without `--summary`, the raw paginated `data` array is returned under
`audit`.

### overview
- method: GET (six+ parallel requests)
- flags: --full, --concurrency (default 5), --experiments

note: this is a depth-1 top-level command (no subcommand). aggregated
project dashboard: fetches active experiments, setup experiments, gates,
holdouts, exposure counts, and alerts in parallel, then fetches
pulse_results for up to 10 active experiments (or all with `--full`),
bounded by `--concurrency`. the alerts endpoint may not exist on every
project and is treated as non-fatal (returns `[]` on error). pulse
fetches use cuped=true, confidence=95. the output schema:
`{generated_at, project_summary, experiments, gates, stale_gates, holdouts, exposure_counts, alerts}` with `project_summary` counting `active_experiments, setup_experiments, total_gates, stale_gates, active_holdouts, active_alerts`. each active experiment is enriched with its `pulse` field when fetched.

### config > add
- args: name (required)
- flags: --api-key (required), --base-url, --format

writes the named project entry into `~/.config/sgx/config.json` with file
mode 0600 and dir mode 0700. if no `default_project` is set, this entry
becomes the default. updates the entry in place if the name already exists.

### config > remove
- args: name (required)

removes the named project. if the removed project was the default, the
default is reassigned to an arbitrary remaining project (or cleared if
none remain). errors if the named project does not exist.

### config > list

lists all projects with api keys masked. for a legacy flat config (no
`projects` map but with a top-level `api_key`), a single row named
`(legacy)` is shown.

### config > use
- args: name (required)

sets `default_project` in the config file. errors if the named project
does not exist.

### config > current

shows the resolved active project: from `--project` (source `flag`),
else `default_project` (source `default`), else legacy api_key (source
`legacy`). errors if no project is configured.

### version

note: this is a depth-1 top-level command (no subcommand). prints
`{version, go_version, os, arch}` wrapped in the standard success
envelope.

## patterns

**dotted command names in envelopes.** every envelope's `command` field uses
a dotted form (`experiments.list`, `gates.refs`, `audit.summary`,
`config.add`). depth-1 top-level commands use the bare name
(`exposures`, `reports`, `audit`, `overview`, `version`). this lets pipe
consumers route on the command field instead of parsing argv.

**split stdout/stderr.** machine output (the json envelope) always goes to
stdout; human diagnostics — including the duplicated `Error: <msg>` line,
the `Hint: <text>` line, tips like "tip: no filters specified", verbose
trace lines (`> GET ...`, `< 200 OK ...`), and "auto-resolved" warnings —
go to stderr. on error, both happen: the json error envelope is on stdout
AND the human Error/Hint lines are on stderr, so a script piping stdout
gets clean json while a human runner sees the error in their terminal.

**verbose tracing.** `--verbose` causes the http client to print each
request line (`> GET <url>`) and response line (`< <status> <text>
(<elapsed>, <bytes>)`) to stderr, plus retry notices on 429/network
errors. this is operator-facing diagnostic output, not part of the data
contract.

**error hints.** on 400 for `/pulse_results` paths, a hint suggests
omitting `--control`/`--test` to auto-resolve. on 401, the hint points
at credential sources. on 403, it suggests the api key may lack
permissions. on 404 for `/reports`, it suggests trying an older date
(reports lag); on 404 for `/experiments/`, it suggests listing
experiments. on 429, it suggests reducing concurrency.

**pagination semantics.** the global `--no-paginate` flag and a non-zero
`--page` both disable auto-pagination. when neither is set, `c.GetAll`
follows `nextPage` urls up to a hard cap of 20 pages and merges all
page arrays into a single `data` array. the final `pagination` object
in the envelope reflects the last page seen.

**partial-failure aggregation.** for `experiments inspect`, `overview`,
and `gates refs`, secondary endpoints failing does NOT fail the command —
their slot in the merged result becomes `null` (inspect, overview
pulse) or `[]` (gates refs). only when the primary or all subrequests
fail does the command return an error.

**table rendering is selective.** the `--format table` flag is only wired
for: experiments.list, experiments.get, gates.list, metrics.list,
events.list, events.catalog, holdouts.list, layers.list, segments.list,
config.list, audit.summary, overview. other commands silently fall back
to json rendering when `--format table` is passed. when stdout is a TTY,
table uses `table.StyleLight`; otherwise `table.StyleDefault`.

**api key masking.** `config list` masks each api key to
`<first8>***<last4>` for keys longer than 10 characters; shorter strings
become `***`. no full api key is ever printed.

**read-only by design.** every command issues HTTP GET only. there are no
POST/PATCH/DELETE handlers. consequently, no command sets
`destructive: true`, no `--yes`/`--dry-run` flag exists, and no
confirmation prompts are wired. `config remove` deletes a local config
entry only (no api call, no remote effect) and is treated as a local
config edit, not a destructive operation.

**no agent envelope mode.** the success envelope is the only output mode;
there is no separate `--agent`/`AGENT_MODE` toggle, no hint field inside
the success envelope (hints live only in the error envelope's stderr
companion and APIError.Hint), no parent-process detection, and no
sandbox_url. these are deliberately absent.

**colon-bearing metric ids.** metric ids embed `::` (e.g.
`add_to_cart::event_count`); they are passed through to the api path
literally without url-encoding.

## distribution

- install: `go install example.com/sgx/cmd/sgx@latest`, or
  `make install`, or download a tarball from goreleaser releases
- platforms: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64
- license: MIT (upstream); spec licensed ISL
