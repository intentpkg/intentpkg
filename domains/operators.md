# operators — the typed vocabulary (internal)

> the closed operator set is the LLM-to-LLM interlingua: emitted at describe
> time, compiled into deterministic test scaffolds by the test author, checked
> by the fresh-context reviewer, and consulted by the dynamic-gate escalation
> matrix. **this file is legitimately readable by both TEST contexts** — the
> test author and the redacted fresh-context reviewer — because a reviewer
> cannot verify scaffolding against a table it is not allowed to see; it
> carries shared vocabulary, never authoring rationale. it is internal
> vocabulary: no developer surface references an operator name — developer-
> facing text speaks plain language ("must prompt before delete"). the build
> stage sees operators only as `operators_used` annotations in the ledger
> (`tests/intent-map.yaml`) plus the escalation matrix below.

## honest caveat (read first)

operators narrow the temporal-behavior gap; they do not close it. beyond the
deterministic always-emit table below, emission is LLM judgment — the
describer *should* emit `blocks_on(stdin)` on a confirmation-prompt intent
but may miss it. downstream contexts must treat the absence of an operator on
an intent as "fall back to prose interpretation", never as "this behavior is
forbidden". prose-only intents still work; they are marked
`interpretation_dependent: true` in the ledger so a reader knows where the
brittle joints are.

## the vocabulary (closed at 11)

do not invent operators outside this set — a shared vocabulary is the whole
point. the set is closed at 11 and grows only via a bundle change on the back
of a documented trial failure, never inline. that is how it last grew, from 8
to 11: the sgx and cli-tool trials surfaced `writes_to`, `merges_responses`, and
`tolerates_partial_failure`.

| operator | meaning |
|---|---|
| `blocks_on(stream)` | the operation blocks waiting for input on the named stream (e.g. `stdin`, an HTTP body) until it arrives — closes the namectl-v2 stdin-blocking gap |
| `exits_with(code)` | the process exits with the named integer code (cli-tool primarily) |
| `responds_with(status)` | the HTTP response carries the named status code (service primarily) |
| `times_out_in(duration)` | the operation completes within the named duration or fails |
| `is_idempotent` | repeated invocations are safe and equivalent in effect |
| `is_destructive(reversibility)` | the operation mutates or deletes state; reversibility is `irreversible` or `recoverable` (closes a `cache purge` reversibility ambiguity) |
| `requires_auth(scheme)` | the operation must be authenticated via the named scheme |
| `produces(format)` | the operation's output is in the named format (`json`, `table`, `text`, …) |
| `writes_to(stream)` | the operation writes the (structured or human) output to the named stream (`stdout`, `stderr`) — closes a split-stream gap surfaced at extraction; commonly composes with `produces(format)` to assert "structured JSON on stdout, human text on stderr" |
| `merges_responses(n_parallel)` | the operation fans out `n_parallel` sub-requests (typically to different upstream endpoints) and merges the results into a single response — closes the sgx parallel-fetch pattern surfaced at derivation and test authoring (`experiments inspect` 6-way, `gates refs` 3-way, `overview` 6+-way). composes with `tolerates_partial_failure` when secondary fetches may fail without aborting the primary result |
| `tolerates_partial_failure(placeholder)` | when one or more of a composed operation's sub-requests fails, the response includes a placeholder value (`null`, `empty_array`, `error_object`) for the failed portion rather than aborting the whole operation — closes the sgx `overview` and `experiments inspect` partial-failure pattern where secondary metric fetches yield null on failure |

**annotation syntax.** in rule blocks and in the ledger an operator is a
`- <name>: <value>` entry: `- blocks_on: stdin`, `- exits_with: 1`,
`- is_destructive: irreversible`, `- times_out_in: 5s`. boolean operators
take an explicit value, and `false` is an asserted negation, not absence —
`is_idempotent: false` on a refresh-token rule means "must NOT be idempotent;
a used refresh token must not work again", and the scaffold inverts to
run-twice-expect-the-second-to-fail. no entry at all means no claim (the
honest caveat above).

**operator values follow the spec, not the rule prose.** when a rule's intent
text and the spec's declared semantics disagree — e.g. the rule's prose says
"exit 3 = auth failure" but the spec assigns exit 3 to argument-validation
errors — fire the rule and substitute the spec's value into the placeholders
and the operator (`exits_with: <spec value>`), surfacing the contradiction in
the intent body. the rule governs *whether* an intent is emitted; the spec
governs *what values* placeholders and operators carry. silently suppressing
the rule instead would be the mirror failure of the anti-injection statement
(see `common.md`).

## deterministic emission (always emit)

some field→operator mappings are mechanical and must fire every time the
field is present, so the highest-value temporal/safety behavior never depends
on the model noticing it:

- a command/route with `destructive: true` → **always** emit
  `is_destructive(<reversibility>)`, and for an interactive client also
  `blocks_on(stdin)` on its confirmation intent.
- an `interactive: true` prompt intent → **always** emit `blocks_on(stdin)`.
- an auth-error exit/status intent → **always** emit `exits_with(<code>)`
  (cli-tool) or `responds_with(<status>)` (service) plus
  `requires_auth(<scheme>)`.
- a paginated list command (`paginated: true`) → **always** emit
  `produces(<format>)`.

beyond this table, emission is judgment. the table is auditable after the
fact: a `destructive: true` field with no `is_destructive` intent anywhere in
the ledger is an emission failure, not a style choice.

**`writes_to(stream)` from prose signals.** when an intent's prose context
describes machine output written to stdout, emit `writes_to(stdout)`
alongside any `produces(format)` on the same intent; when prose describes
`Error:` / `Hint:` / diagnostic lines on stderr, emit `writes_to(stderr)` on
the relevant intent. the sgx trial surfaced this: a derivation emitted zero
`writes_to` operators on a spec whose every command path described
split-stream behavior, which silently shifted the burden into test helpers.
the prose carries the signal; reading it is the describer's job.

## operator → test scaffold patterns

scaffold a deterministic check from each operator where it appears on the
intent. prose-only intents (no operator) get a best-effort test from the
intent text, marked `interpretation_dependent: true` in the ledger.

| operator | test pattern |
|---|---|
| `blocks_on(stream)` | pipe an empty/incomplete value into the named stream; assert the process is still alive after a short timeout (this distinguishes blocking from immediate exit — the namectl-v2 gap). then provide valid input; assert progress. |
| `exits_with(code)` | trigger the relevant code path; capture the exit status; assert it equals the operator's value. |
| `responds_with(status)` | fire the relevant HTTP request; assert the response status code equals the operator's value (service domain). |
| `times_out_in(duration)` | inject a controlled delay greater than the operator's duration (a stub or slow upstream); assert the operation fails within that bound, not silently hangs. |
| `is_idempotent` | run the operation twice with identical inputs; capture observable state after each run; assert no incremental change between run 1 and run 2. (negated form `is_idempotent: false`: run twice, assert the second invocation fails or is rejected.) |
| `is_destructive(reversibility)` | irreversible: pipe `n` (or no consent) to stdin; assert the operation does not execute and exits non-zero. then run with `--yes`; assert it proceeds. recoverable: assert `--dry-run` (where declared) produces no effect; assert post-state can be recovered if the spec describes how. |
| `requires_auth(scheme)` | run without credentials; assert unauthorized signal (status 401/403 for service, exit code per `exits_with` for cli-tool). run with valid credentials; assert success. run with invalid credentials; assert a distinct error from "no credentials". |
| `produces(format)` | trigger the command; capture stdout (or the response body); assert it parses as the named format (`json.loads`, `yaml.safe_load`, table parser, etc.) and is non-empty. |
| `writes_to(stream)` | capture stdout and stderr separately; assert the relevant payload appears on the named stream and **does not** appear on the other. composes with `produces(format)` — a `produces(json) + writes_to(stdout)` intent yields a test that asserts stdout parses as JSON and stderr does not (or is human-text only). |
| `merges_responses(n_parallel)` | stand up a fake upstream that records the URLs it receives; trigger the command/route; assert `n_parallel` distinct URLs were called within a short window (concurrent, not sequential — check timing); then assert the merged response contains the expected fields from all `n_parallel` source endpoints. |
| `tolerates_partial_failure(placeholder)` | with the fake upstream, deliberately fail one or more of the parallel sub-requests (return 500 or hang); trigger the operation; assert the response still succeeds at the primary level and that the failed portion is filled with the declared placeholder (`null`, `[]`, or an error object) — not absent and not blocking. composes with `merges_responses`. |

**composition.** if multiple operators apply to one intent, each contributes
its own assertion. a confirmation-prompt intent typically carries
`blocks_on(stdin)` + `is_destructive(irreversible)`, and the test asserts
both: the prompt blocks, and `--yes` is required to bypass.
`merges_responses` composes with `tolerates_partial_failure` (fan out, and
survive a failed leg); `produces(format)` composes with `writes_to(stream)`
(the payload parses as the format *and* lands on the right stream).

**measurement-only intents.** advisory-tier intents with no operator (typical
of the performance category — binary size, startup time) are measurement-only
by design: scaffold them as logging-style measurement tests (`t.Logf` or the
language equivalent) that record the value without ever failing the suite,
mark them `interpretation_dependent: true`, and make the non-asserting nature
visible in the test itself (name or comment) so a reviewer sees it on
inspection. a measurement-only test that *should* have a threshold but
doesn't is a quality flag to surface, not a required-check fail.

## synthesized placeholders

two placeholder kinds appear in rule intent text and mechanical checks.

**field placeholders** resolve verbatim from the spec: `{name}`,
`{route.method}`, `{route.path}`, `{tool.name}`, `{commands.*.*.path}`, and
the wildcard captures of a `for_each` binding — `{group}`, `{cmd}` from the
cli-tool depth-2 `commands.*.*` binding (a depth-1 command enters via the
synthetic root-group annotation; see `cli-tool.md`). a `| default:` pipe
supplies a fallback when the field is absent:
`{commands.*.*.destructive_reversibility | default: irreversible}`.

**synthesized placeholders** are computed from the spec by the conventions
below — they cannot be read off a single field:

| placeholder | domain | synthesis |
|---|---|---|
| `{all_group_names}` | cli-tool | the top-level keys under `## commands` |
| `{required_args_placeholder}` | cli-tool | syntactically valid filler for every required arg the command declares (`commands.*.*.args`), so a scaffolded invocation reaches the behavior under test instead of dying on arg validation |
| `{first_api_command}` | cli-tool | the first command in `## commands` declaring a `method` field — a representative api-backed invocation |
| `{auth_env_vars}` | cli-tool | the environment-variable names listed in `api.fields` (the credential sources) |
| `{port}` | service | `stack.port` if the spec declares it, else a free port chosen at test time |
| `{valid_test_token}` | service | minted per `## testing_infrastructure`; without that section, inferred from the auth scheme (slower, flakier) |
| `{expired_test_token}` | service | as `{valid_test_token}`, with an expired `exp` claim |
| `{all_tool_names}` | mcp-server | the keys of the `## tools` section |
| `{tool.valid_sample}` | mcp-server | the example valid input recorded per tool in `## tools` prose at describe time |
| `{input_without_required_field}` | mcp-server | `{tool.valid_sample}` with one required field removed (drives the missing-required-field error path) |

honest note: synthesized values are not deterministic across implementations
— two runs may fill them differently. the assertion a placeholder serves is
the contract; the filler value is not.

## dynamic-gate escalation matrix

a static check cannot see a runtime data race — the multi trial proved it
(`go vet` passed a frozen harness that the race detector then flagged). the
concurrency-class operators are the mechanical trigger:

| signal | mandatory dynamic gate |
|---|---|
| `merges_responses` on any intent | race gate |
| `tolerates_partial_failure` on any intent | race gate |
| `times_out_in` on any intent | race gate |
| spec `## patterns` prose describes concurrency | race gate |
| none of the above | compile/static gate only |

`blocks_on` is **not** a concurrency trigger: a blocking read on stdin (or an
HTTP body) is sequential — there is no shared state to race. It earns the race
gate only when it co-occurs with a concurrency operator or concurrency prose
(the rows above). A sequential CLI with a stdin confirmation prompt runs the
compile/static gate only.

the race gate is the stack adapter's race-gate command (see `_stacks/go.md`)
— executed, with verbatim command and output pasted as evidence, never
narrated. where it runs:

- **TEST, review context:** run the race gate against the frozen tests with a
  trivial stub implementation; a race is not-ready. if the budget cannot run
  it here, say so in the review block and require the build's first iteration
  to run it (it does anyway, below).
- **BUILD:** on any triggered signal, the first iteration is a race run and
  the suite stays race-first thereafter. a race in generated source is a
  normal fix; a race in a frozen test is a `frozen_test_defect` — the freeze
  rule binds: surface it through the defect valve, never patch the test in
  place.
- **defect-valve re-gate:** after any approved frozen-test repair, the full
  suite re-runs under the race detector — never file-scoped.

## the review check (operator scaffolding)

the fresh-context reviewer verifies scaffolding against this file's patterns
table and the ledger's `operators_used` provenance:

- for each operator recorded on an intent, the scaffold pattern from the
  table above must appear in the test. **shared helpers count**: if the
  scaffold lives in a helper function the test calls (e.g. an exit-code
  assertion helper for `exits_with(3)`), read the helper's contract and
  confirm the operator is materially exercised. an operator on the intent
  with no scaffold in the test or its helpers is a required-check fail.
- a scaffold must be the deterministic pattern, not the operator paraphrased
  into prose; judge the assertions, not the description of them.
- the deterministic-emission table above is part of the audit: a triggering
  field with no always-emit operator anywhere in the ledger is an emission
  failure to surface.
