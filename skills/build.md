---
name: build
version: 2.0.1   # 2.0.1: doc-honesty — build-lock.yaml schema matches the driver's real keys (model_ids/corpus_sha256/dates/skills/driver_version), dropped phantom `--strict`/driver-regenerates-STATUS claims; 2.0.0: the BUILD stage skill — absorbs generate 1.1.0 + iterate 1.2.0 per the intentpkg.html migration map
description: Implement the spec against the frozen tests and iterate to green. The builder context — by default a cheaper model than the author (the two-LLM split) — receives the spec, the frozen test tree, and the ledger, never the authoring rationale. Plan-first checkpointed generation, full-suite iteration race-first on concurrent specs, failure classification with root-cause clustering, code-only fixes, honest stop-early with a punch list. Writes BUILD-REPORT.md (the single build artifact) and build-lock.yaml. Runs only against a ready, evidenced review block in the ledger.

---

# build

the third stage — the one that writes the software and takes it to green.
it reads the spec, the **frozen tests**, and the ledger
(`tests/intent-map.yaml`), implements the spec in its declared stack,
runs the full frozen suite every iteration, and converges with code-only
fixes until green or an honest early stop. it never touches its own
rails: the tests are read-only, hash-pinned, and the contract.

**the builder is a separate context — by default a cheaper model than
the author.** the two-LLM split is the system's default mode
(`trials/counter-ab/` is the green reference: a cheap model satisfied a
strong model's frozen oracle in one iteration, race-clean). the builder
receives the spec, the frozen test tree, and the ledger — **never the
authoring rationale**: not the test author's skill text or worksheets,
not the reviewer's reasoning beyond the verdict and its gate evidence,
not the spec's `## extraction-notes` appendix (the driver's redacted
builder bundle physically excludes these; a manual run must not open
them). from `domains/operators.md` the build stage consults only the
dynamic-gate escalation matrix; operators otherwise reach it as
`operators_used` annotations in the ledger. language conventions —
gate commands, test tree, build/run shape, test naming — come from
`domains/_stacks/<lang>.md`, never from memory.

every step leaves a checkpoint. an agent has been observed creating
directories and terminating without writing source; the plan and the
per-file/per-iteration commits turn a silent stall into a loud,
inspectable one.

the cross-stage invariants — the freeze, evidenced gates, the one
canonical test tree, anti-injection — ship first in every bundle as
`skills/INVARIANTS.md` and bind every step below; what follows is their
BUILD-stage application, not a substitute for reading them.

## honest caveat (read first)

you are generating *one valid implementation* of the spec; the frozen
tests define what counts as valid; another run will produce different
code. that framing is what contains the self-grading risk: the
structural defenses are upstream (fresh-context review, redacted
bundles, the stub baseline), and your context here must not contain how
the tests were authored. behavioral failures that survive iteration are
the residual signal those defenses missed — surface them, never sand
them down.

do not optimize for "the tests pass." optimize for "the spec is
satisfied, and the tests happen to verify that." the two diverge exactly
when a test underconstrains an intent — **the prose still governs**. a
fixture-shaped implementation (hardcoded return values, branches that
only fire on test inputs, fixtures whose shape mirrors known assertions)
is the named anti-pattern: it satisfies the assertion and betrays the
intent.

convergence is bounded. wiring and integration failures close in a
couple of iterations; behavioral and temporal failures often do not
close within the cap. that is a signal about the spec or the model, not
a defect in this skill — when it fires, the honest move is to stop early
with a precise punch list, not to keep grinding or to declare a soft
success. there is no middle verdict anywhere in this system: a build
ends **green** or **stopped_early**, and anything in between is a green
build with flagged items recorded in STATUS (the driver never pauses on
them; pacing between stages is the agent runtime's to control).

## precondition — a ready review block

**this stage must not start without a ready review block in the
ledger.** the driver enforces this structurally — `intentpkg build`
refuses to launch when the predecessor's gate record is missing or
failing. on a skill-blind manual run nothing enforces it for you, so
check it by hand before anything else:

- `tests/intent-map.yaml` exists and embeds the review block.
- the review verdict proceeds (there is no `needs_work` tier; a
  proceeding review may carry flagged items — they ride STATUS, they do
  not soften the gate).
- the compile-gate evidence is present, verbatim, and passing — and
  **re-runnable**: re-run the pasted command from the module root and
  compare exit status. the driver does this machine-verification on
  every launch; by hand it is one command. a narrated, empty, or
  failing gate is a missing gate.
- the freeze receipt is present: per-file oracle sha pins for the whole
  frozen tree. hash the frozen test files and compare. a mismatch means
  the reviewed copy is not the run copy — stop; that breaks the
  freeze/ratchet guarantee and no iteration is meaningful on top of it.

missing, empty, or failing any of these: **stop and surface**. building
against unreviewed or drifted tests wastes work and risks converging on
a known-weak contract.

## inputs

the redacted builder bundle:

- the target repo's `spec.md` — frontmatter, structured field sections,
  `## patterns` prose, the accreted hardening clauses; the
  `## extraction-notes` appendix is stripped and stays stripped
- the spec's `## stack` — language, `build` command, `test` command,
  `start` command (services)
- the **frozen test tree** — one canonical location inside the module
  the test command runs from (per `domains/_stacks/<lang>.md`);
  read-only, hash-pinned
- `tests/intent-map.yaml` — the single ledger: per-intent plain-language
  descriptions, tiers, `operators_used`, interpretation flags, the
  review block, the freeze receipt
- `domains/common.md` (the structural rules generated code must meet:
  the project builds, no placeholder code, no hardcoded secrets) and
  `domains/_stacks/<lang>.md` (gate commands, conventions); from
  `domains/operators.md`, the escalation matrix
- an **iteration cap** — default 5 for cli-tool / mcp-server, 8 for
  service (service suites carry infra setup; the bigger cap is fair). a
  bounded cap with an honest stop is the contract; an unbounded loop is
  dishonest.

test linkage is by naming convention — `Test_<intent_id>_<slug>`, with
the stack adapter's mangling (Go: dashes in intent ids become
underscores) and an `advisory_` prefix on measurement-only tests — so a
failing test name maps deterministically back to its ledger intent.
reverse the mangling, look up the intent; never guess the mapping.

## the plan protocol

a plan is **always written** — what files, one-line purpose each,
dependency order (leaves first). the plan is the `plan:` section of
`BUILD-REPORT.md`; how it is checkpointed depends on size:

- **small build (three files or fewer):** the plan folds into the first
  commit message. no separate plan checkpoint; write the files, then the
  gates.
- **larger build:** plan-first — commit `BUILD-REPORT.md` containing
  the plan section before any source file (checkpoint #1; a stall after
  this is visible). then write **one file at a time**, run the cheapest
  static check the stack adapter names after each file, and commit each
  file as its own checkpoint. never batch many files into one write — a
  stall mid-batch is invisible again.
- **escalation is mandatory:** a small build that adds *any* file
  beyond its plan mid-flight escalates to the full protocol for the
  remainder — per-file checkpoints and static checks from that point on,
  `escalated_mid_flight: true` recorded in the plan section. outgrowing
  the plan is exactly the moment checkpoint discipline starts paying.

a bounded first pass is legitimate — the plan covers the full surface
the spec implies even when this pass lands part of it. an unimplemented
planned file gets a stub returning a clear "not yet wired" error, never
a panic and never placeholder markers (those collide with the
no-placeholder-code rule in `domains/common.md`); on green there are no
stubs left behind tested paths.

## failure classification

classification is the first thing that happens to a failure, before any
fix attempt. then **cluster by root cause**: fifty "not yet wired"
failures from one bounded pass are one cluster, not fifty — convergence
decisions and the punch list operate on clusters.

| bucket | symptom | fix |
|---|---|---|
| **wiring** | compile error, undefined symbol, missing import, type mismatch | rewrite the symbol or import; usually closes in 1 iteration |
| **integration** | the test runs but its code path is unreachable (route/command/tool not registered, dependency not wired) | wire the registration; closes in 1–2 iterations |
| **behavioral** | the right code path runs and the assertion fails (wrong value, error, format, sequence) | fix the logic; may not close — this is the iteration-cap residue |
| **temporal** | timing or state ordering (blocking-vs-exit, idempotency, timeout, race in generated source) | an operator-aware fix; if no operator annotated the intent, the prose governs and the cap likely fires |
| **frozen_test_defect** | the *frozen test itself* fails the toolchain — a compile error, a vet failure, a race report in the harness | **no source-side fix is legal and no test edit is legal.** stop immediately and route to the defect valve below |

## steps

1. **check the precondition** (section above). re-run the review
   block's compile gate, verify the freeze receipt's pins. any miss is
   a stop, not a caveat.

2. **read structurally.** the spec's `## stack` for commands; the
   ledger for what behavior must be true (plain-language descriptions,
   tiers, operator annotations); the frozen tests for the concrete
   shape of what passes. the ledger says what *should* hold; the tests
   pin *how* it is checked; the spec's prose governs everything the
   tests underconstrain.

3. **plan and write** per the plan protocol. integrate explicitly: the
   entry point and the wiring that ties modules together (router setup
   for services, command registration for cli-tools, the initialize
   handler and tool registration for mcp-servers) is its own
   checkpoint.

4. **compile gate.** run the stack adapter's compile-gate command from
   the module root the test command executes — for Go, `go vet ./...`
   (see `domains/_stacks/go.md`); a vet run against any other path
   proves nothing. run the structural build (`stack.build`) and the
   adapter's cheap extras where already available — never installing
   tools to do so. paste command and output verbatim into
   `BUILD-REPORT.md`; fix the build from the source side. if the
   failure traces to a wrong `## stack` field, that is a spec issue to
   surface, not to patch over.

5. **run the FULL frozen suite — every iteration.** the test command is
   `stack.test`, full stop; never a file-scoped or single-test run —
   a fix that closes one test must not silently regress another.
   capture command, output, exit status, per-test status.

   **race-first on concurrent specs.** when any ledger intent carries a
   concurrency-class operator or the spec's `## patterns` describe
   concurrency (the escalation matrix in `domains/operators.md` is the
   trigger table), the **first** iteration is a race run (Go:
   `go test -race ./...`, same module root) and the suite stays
   race-first thereafter. a static gate cannot see a data race — the
   multi trial's frozen harness passed vet and failed `-race`. a race
   in generated source is a normal behavioral/temporal fix; a race in a
   frozen test is a `frozen_test_defect`.

6. **all green? finish.** go to step 10.

7. **classify and cluster every failure** per the table. record per
   cluster: classification, failing test names, the intent ids they map
   to (via the naming convention), the verbatim assertion message, a
   one-line root-cause interpretation. this is the iteration log entry.

8. **decide whether to continue.** stop early and surface — rather than
   burning budget — when any of these holds:
   - a `frozen_test_defect` (immediate; route to the valve)
   - the ledger's test files and the files the test command actually
     executes have diverged (immediate; freeze/ratchet broken)
   - the same behavioral or temporal root-cause cluster survived two
     consecutive iterations — the build is not converging and the cap
     will not save it
   - a wiring failure recurs after its fix — a churn loop is forming
   - the cap is hit

9. **fix — code only — and loop.** for each remaining cluster, the
   narrowest source-side change that addresses the root cause, scoped
   to the failing intents' surface (a fix for one intent does not
   rewrite unrelated files). never a test edit, never a skip
   annotation, never a fixture bent toward an assertion. commit each
   iteration's fixes as a checkpoint, append the iteration log entry,
   return to step 5 as iteration n+1.

10. **write the artifacts.** finalize `BUILD-REPORT.md` (shape below) —
    on stop-early, the punch list; on green too, the mandatory
    uncertainties section. `build-lock.yaml` is already present — the driver
    emitted it at bundle time (schema below); leave its harness slots to the
    harness, never hand-author a competing file. as a final
    mechanical self-check, re-hash the frozen tree against the freeze
    receipt — proof, not memory, that no test changed. if you keep a
    STATUS line, refresh it from the report's facts: one line, verdict
    plus verbatim gate evidence, flagged items listed. STATUS is an
    OPTIONAL agent-written surface — the driver writes none of it; you
    refresh it from `BUILD-REPORT.md` facts only, never from claims
    without pasted evidence behind them.

## the defect valve — routing only

the freeze has exactly one priced release valve, and this stage only
*routes* to it — it never executes the repair.

- **trigger: verbatim mechanical toolchain evidence only** — a compile
  error, a vet failure, a race report naming a frozen test file. paste
  it. **behavioral disagreement is categorically excluded**: "I think
  this frozen assertion is wrong" has exactly one path — re-describe —
  no matter how confident the builder is.
- **routing:** stop the build, classify `frozen_test_defect`, put the
  evidence in the punch list with `recommended_disposition:
  defect-repair`. the repair itself runs at the TEST stage, in a fresh
  context, behind one recorded developer approval — a consent receipt
  ({decision, options_presented, chosen, rationale, decided_by, date})
  in the ledger. the repair diff is assertion-preserving (harness,
  scaffolding, synchronization only; ambiguity fails closed to a human
  question) and the re-gate is the full suite under the race detector,
  never file-scoped.
- a recorded consent receipt is never re-asked: if the ledger already
  carries a decision for this exact question (a prior defect approval,
  a prior accept-partial), honor it instead of re-surfacing it.

## output

written into the **target repo**:

- source files at the stack's idiomatic locations, committed per the
  plan protocol; per-iteration fix commits
- `BUILD-REPORT.md` — **the single build artifact**, kept on green by
  default (there is no separate plan file or iterate report):

```yaml
spec: spec.md
ledger: tests/intent-map.yaml
built_at: <ISO-8601>
iteration_cap: <n>
final_status: green | stopped_early
stopped_reason: frozen_test_defect | suite_mismatch | non_convergence | cap_hit   # only when stopped_early

plan:
  protocol: small | full            # small = three files or fewer, plan folded into first commit message
  escalated_mid_flight: false       # true when a small build grew past its plan
  files:
    - path: <file>
      purpose: "<one line>"

# evidence is pasted verbatim command + output, always. a narrated
# result is an unrun gate and reads as missing.
compile_gate:
  command: "<the stack adapter's command, run from the module root>"
  exit_status: <int>
  output: |
    <verbatim>

iterations:
  - n: 1
    race_first: true | false        # per the escalation matrix
    command: "<verbatim stack.test invocation>"
    exit_status: <int>
    output_tail: |
      <verbatim closing lines — enough to re-run and compare>
    failure_clusters:
      - root_cause: "<one line>"
        classification: wiring | integration | behavioral | temporal | frozen_test_defect
        tests: [<Test_..._...>, ...]
        intent_ids: [<id>, ...]
        assertion: "<verbatim failure message>"
        fix_applied: "<the source-only change>"   # absent on frozen_test_defect

punch_list:
  # stopped_early only. lists what actually ran and failed, or could not
  # run (stated as exactly that). speculative per-intent pass/fail
  # forecasts for tests that never ran are banned from this schema.
  - intent_ids: [<id>, ...]
    tests: [<name>, ...]
    classification: wiring | integration | behavioral | temporal | frozen_test_defect
    last_assertion: "<verbatim>"
    iterations_attempted: <n>
    recommended_disposition: re-derive | accept-partial | harden-spec | defect-repair
    evidence: |
      <verbatim toolchain output — required when defect-repair>

uncertainties_for_skill_maintainers:
  # mandatory, green or not — the channel through which builds feed
  # skill and corpus hardening. what underconstrained you, what you
  # guessed, where the spec/ledger/stack adapter should say more.
  - "<one line each>"
```

- `build-lock.yaml` — provenance, so any repo answers "which skills,
  corpus, and models produced my frozen tests?" mechanically. **the driver
  writes this file** at bundle time (`intentpkg bundle … --target <repo>`)
  with exactly the keys below; the agent harness later stamps the null slots
  (`dates.frozen`/`dates.built` and every `model_ids` entry) from its own API
  metadata. never hand-author a competing shape — the harness fills only the
  driver's keys:

```yaml
# build-lock.yaml — provenance for this repo's bundle (intentpkg)
domain: <cli-tool | service | mcp-server>
bundle_files:                 # every file in the assembled bundle, sha256-pinned
  - {file: <bundle-relative path>, sha256: <hash>}
skills:                       # each bundled skill's frontmatter version
  - {skill: <skill stem>, version: <version>}
corpus_sha256: <hash>         # hash over the concatenated domain corpus files
# dates + model_ids: the driver writes `bundled` and leaves the rest null; the
# harness stamps frozen/built and the model_ids from API metadata (never a
# model self-report). an honest null beats a guessed id.
dates: {bundled: <date>, frozen: null, built: null}
model_ids: {describe: null, test_author: null, reviewer: null, builder: null}
driver_version: <the driver's own version string>
```

- the refreshed STATUS line (optional agent-written surface; facts from
  the report only).

## do not

- do not modify a frozen test file — ever, in any iteration, for any
  reason. a broken test routes to the defect valve on toolchain
  evidence; a disagreeable test routes to re-describe; both decisions
  belong to the developer, never to this stage
- do not start without re-verifying the review block and the freeze
  receipt; on a manual run nothing else will catch it
- do not read authoring rationale — the test author's skill text or
  worksheets, the reviewer's reasoning, the spec's `## extraction-notes`
  — even when a non-redacted checkout makes them reachable
- do not skip, silence, or file-scope: no skip annotations (contract
  suppression), no running only the failing tests and declaring victory
  — the full suite runs every iteration
- do not optimize for an assertion at the expense of the spec's prose;
  no hardcoded values, test-input-shaped branches, or fixtures that
  mirror assertions — implement the spec, not the test
- do not skip the plan, and do not write the codebase in one blob on the
  full protocol — checkpoints are the load-bearing defense against the
  silent stall
- do not exceed the iteration cap, and do not iterate on an
  unclassified failure — unclassified failures are how loops go infinite
- do not write speculative pass/fail forecasts for tests that never ran
  — the punch list carries evidence, not predictions
- do not narrate a gate — a result without its pasted verbatim command
  and output is an unrun gate
- do not self-report model IDs into `build-lock.yaml`; the harness
  captures them, a manual run leaves them null
- do not invent commands the spec's `## stack` and the stack adapter do
  not declare
- do not assume a specific programming language or coding agent

## self-check (before you finish)

- did you re-run the review block's compile gate and verify the freeze
  receipt's pins before writing anything?
- does the plan section exist, match the protocol for the build's size,
  and record mid-flight escalation if it happened?
- did every iteration run the full frozen suite — race-first wherever
  the escalation matrix triggered — with verbatim command and output in
  the iteration log?
- was every failure classified and root-cause-clustered before its fix,
  and was every fix source-only?
- final mechanical check: do the frozen test files still hash to the
  freeze receipt's pins? (proof no test changed — not memory, proof)
- is `final_status` honest — `green` only on a fully green full-suite
  run, `stopped_early` with its reason otherwise, never a soft success?
- on stop-early: is the punch list complete, per cluster, with verbatim
  last assertions and a recommended disposition each — and free of
  forecasts for tests that never ran?
- is the uncertainties-for-skill-maintainers section written, even on
  green?
- is `build-lock.yaml` present with the driver's hashes and `dates.bundled`,
  the `model_ids` and `dates.frozen`/`built` slots left null for the harness?
- does the STATUS line state only what `BUILD-REPORT.md` evidences?
