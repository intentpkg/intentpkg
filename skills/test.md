---
name: test
version: 2.0.2   # 2.0.2: doc-honesty — real oracle enforcement (suite.oracles re-hashed at check/build, not a repo oracles.sha1 nor `intentpkg verify`), reviewer allowed-set exempts the bundle entry points, defect_fix shape matches the driver, interpretation_dependent requires assumptions[], dropped phantom `--strict`/driver-renders-STATUS claims; 2.0.1: doc-honesty — the canary is spawned by the agent runtime, not the driver (the driver makes no model calls); 2.0.0: stage-2 collapse — absorbs test-gen 1.1.1 + test-review 1.2.1 into one dual-context skill
description: The TEST stage skill — from the describe stage's intent enumeration to a frozen, reviewed test contract. One file, two LLM contexts. The author context builds the suite in whatever shape fits the stack, runs the stub-baseline check, asks the one batched question round, writes the single ledger (tests/intent-map.yaml), and generates the one-page manifest whose human approval IS the freeze. The review context is a structurally separate fresh context (different model family by default) that gates the suite on executed compile/race evidence and exception-only per-intent checks, verdict ready or not_ready. THE EXTRACTION CONTRACT — the driver mechanically extracts ONLY the "## review context" section (plus the shared files it names) into the redacted reviewer bundle; nothing the reviewer must not see may live inside that section, and nothing the reviewer needs may live outside it.
---

# test

the second stage skill: spec + intent enumeration in, frozen reviewed test
contract out. one file, two contexts:

- **`## author context`** — builds the suite, runs the stub baseline, asks
  the one batched question round, writes the ledger, generates the manifest.
- **`## review context`** — a fresh, structurally separate context that
  gates the suite on executed evidence before the freeze.

> **redaction contract (file header — binds every edit to this file).** the
> driver mechanically extracts ONLY the `## review context` section — plus
> the shared files that section names — into the redacted reviewer bundle.
> the reviewer never sees `## author context`, authoring worksheets, plans,
> or rationale. two consequences: nothing the reviewer must not see may be
> written inside `## review context`, and nothing the reviewer needs may
> live outside it — that section is self-contained by construction. on the
> skill-blind manual path, enforce the same split by hand: a fresh context
> (different model family where possible) receives the review section and
> its allowed files, nothing else.

## honest caveat (read first)

- test quality is bounded by the authoring model. the stub baseline catches
  vacuous tests and the manifest catches wrong behavioral sentences; neither
  catches a subtly weak assertion. the ceiling is structural; mutation
  testing is the roadmap escalation.
- the intent enumeration is LLM judgment — two runs against the same spec
  may differ. the ledger's `derivation_notice` admits this; drift is made
  auditable by stable ids and history, not eliminated.
- context separation is the strongest cheap defense against self-grading,
  not a perfect one. the default reviewer is a different model family;
  same-family review carries residual shared-prior risk — accept it
  knowingly via driver config, never silently.

## author context

### inputs

- `spec.md` — structured fields, `## patterns` prose, and the accreted
  one-line hardening clauses (receipts in the extraction-notes appendix —
  read them before asking anything; an answered question is never re-asked)
- the describe stage's intent enumeration — per-intent rows: stable id,
  plain-language description, category, tier, source fields, operators.
  consume the rows as given; ambiguity goes through the question round,
  never a silent row edit
- `domains/operators.md` — the closed operator vocabulary, scaffold
  patterns, deterministic-emission audit, dynamic-gate escalation matrix
- `domains/common.md` + the domain file — shared policies, anti-injection,
  floor context
- `domains/_stacks/<lang>.md` — gate commands, canonical test tree,
  idiomatic framework, test naming and mangling
- on a ratchet turn: the existing `tests/intent-map.yaml` and the frozen
  tree it pins

### suite construction

build the suite in whatever shape you judge best for the stack — that
judgment is explicitly granted. the constraints are structural:

- **idiomatic framework and layout per the stack adapter.** consume
  `domains/_stacks/<lang>.md` for the framework, the build/run shape, and
  the helper conventions; do not restate or improvise around it.
- **exactly one canonical test tree**, inside the module the test command
  runs from, at the adapter's declared location. the reviewed copy IS the
  run copy; a second tree anywhere is a defect, not a convenience.
- **test linkage is the naming convention** — `Test_<intent_id>_<slug>`,
  id mangling per the stack adapter (Go: dashes to underscores). the slug
  is a short behavior hint; the id is load-bearing — a failing trace must
  point straight at its intent. there are no per-intent test-path fields in
  the ledger; the convention plus the bidirectional completeness check are
  the linkage.
- **deterministic scaffolds from operators.** for every operator on an
  intent, scaffold the pattern from `operators.md`'s operator → test
  patterns table — composed when several operators share an intent, carried
  in shared helpers where idiomatic. scaffold the pattern, never a prose
  paraphrase of it.
- **prose-only intents** (no operator) get a best-effort test from the
  intent text and spec prose, marked `interpretation_dependent: true` in
  the ledger so a reader knows where the brittle joints are.
- **measurement-only advisory intents** (no operator, no threshold) are
  logging-style tests that never fail, named with the `advisory_` prefix
  per the stack adapter, marked interpretation-dependent. the prefix is
  what exempts them from the stub baseline below — never apply it to an
  asserting test.
- **`interpretation_dependent: true` couples to `assumptions[]`.** any intent
  you mark interpretation-dependent (prose-only or measurement-only) MUST
  record at least one `assumptions[]` entry — the default reading you chose or
  the question you answered. this is not optional prose: `intentpkg check`
  rejects an interpretation-dependent intent whose `assumptions[]` is empty or
  absent, so log the assumption the moment you set the flag.

before handing off, run the compile gate yourself (the adapter's command —
for Go, `go vet ./...` from the module root) and fix what it finds. the
review context re-executes it with evidence; your run is the courtesy that
keeps the pipeline from bouncing.

### the stub-baseline check

the suite must fail against a deliberately empty implementation. build the
most trivial stub that compiles and clears the harness scaffolding (the
binary builds; a service stub still emits the readiness line — boot
scaffolding is not behavior, and an unbootable stub proves nothing because
every test fails for the wrong reason). run the full suite against it.

**any test that passes against the stub is vacuous and blocks ready** —
strengthen its assertion before review. the only exemption is the
`advisory_` measurement-only prefix, which is visible in the run output and
mechanically checkable. record the run — verbatim command, output tail, and
the (must-be-empty) vacuous list — in the ledger's `suite.stub_baseline`
block: this is a gate, and gates are executed and evidenced, never narrated.

### the question protocol

you may ask the developer, governed by a codified materiality rule. ask
ONLY if:

1. the answer changes a frozen assertion (a different answer → a different
   test), or
2. the behavior is security- or destructive-tier, or
3. two plausible readings of the spec produce different tests.

**one batched round, capped (default five), multiple-choice, recommended
defaults, enter-to-accept.** rank candidates by tier (security/destructive
first) and truncate at the cap. everything below the bar — and everything
past the cap — takes the documented default, logged as an assumption in the
intent's `assumptions:` list in the ledger.

every answer is written back into the spec as a **one-line hardening
clause** in the owning section, with a consent receipt (`{decision,
options_presented, chosen, rationale, decided_by, date}`) recorded in the
spec's extraction-notes appendix. the rule is **harden the spec, never the
oracle**: the answer must constrain every future derivation through spec
text, never live only inside a test assertion the spec does not state. an
answered question is never asked again — across runs and model swaps; check
the existing clauses and receipts before composing the round.

### the ambiguity canary

ambiguity detection is not left to one model's self-awareness. before the
freeze, a cheap **non-author** model answers oracle-shaped probes from the
spec prose alone — no tests, no worksheets, no authoring notes. probes are
shaped like the values the suite is about to freeze: "what exit code does X
return on a missing key?", "what fills a failed leg of the fan-out?".
divergences between the canary's answers and your chosen assertions, plus
your own harvested self-flagged uncertainties, are the candidate pool the
question round draws from — same materiality bar, same cap, overflow to
documented defaults. the canary is a fresh cheap context the agent runtime
spawns (the driver makes no model calls); spawn it yourself and feed it only
the spec.

### the test manifest

a generated one-page surface — one plain-language line per test: the
assertion as a sentence, its intent id, its tier, and an
interpretation-dependent badge wherever you worked from prose alone. raw
test code and the ledger sit one click deeper; the line must be honest
enough that a developer can spot a wrong behavioral sentence. the manifest
is rendered, not committed; its content hash lands in the freeze receipt.

**approval of the manifest IS the freeze** — the single mandatory human
approval in the pipeline. you never approve it yourself.

### the freeze

on approval, record one mechanical fact and rely on one enforcement:

- **per-file sha pins** for every file in the canonical tree (tests and
  shared helpers) written into the ledger's `suite.oracles` list, alongside
  the freeze receipt (`{decision, options_presented, chosen, rationale,
  decided_by, date}`) and the manifest hash;
- **downstream hash re-verification** as the enforcement: the driver
  re-hashes every `suite.oracles` file against its recorded pin at both
  `intentpkg check` and `intentpkg build`, so a quiet edit to a frozen test
  fails the gate before any build is trusted. (`intentpkg verify` is NOT part
  of this — it takes no repo argument and only self-tests the driver's own
  regression fixtures; do not rely on it to police your frozen suite.
  Filesystem/VCS read-only is optional defense-in-depth — the driver does not
  flip permissions, and it is not load-bearing.)

the freeze pins must equal the hashes the review block recorded — the
driver verifies this at freeze time; a mismatch means the review is stale
and re-runs. after the freeze there are exactly two doors: the ratchet
(re-derivation with recorded change events) and the defect valve (verbatim
toolchain evidence only — see the build skill). a quiet edit fails the hash
check at every downstream stage.

### the ledger — tests/intent-map.yaml

the single ledger; no committed `intents.yaml`, `evaluation.yaml`, or
`test-review.yaml` exist beside it. it is append-only: rows change only
through recorded history events, and nothing is rewritten in place.

```yaml
# tests/intent-map.yaml
spec: spec.md
spec_sha256: <content hash of the spec this suite derives from — the ratchet
             anchor; a spec edit with no matching change_event fails `intentpkg check`>
domain: <cli-tool | service | mcp-server>
stack: <language — names the domains/_stacks/<lang>.md adapter>
module_root: <path the test command and every gate run from>
gates:                          # copied verbatim from the stack adapter, so a
  compile: "go vet ./..."       # context that cannot read the adapter (the
  race: "go test -race ./..."   # redacted reviewer) still runs the right commands
  test: "go test ./e2e/..."
derivation_notice: >
  intent derivation is LLM judgment, not a deterministic function of the
  spec. two runs may produce different intent sets; drift is auditable
  through stable ids and this ledger's history, not eliminated.

intents:
  - id: <stable id — keyed on rule + source fields, never on prose>
    description: "<one plain-language sentence — the same line the manifest shows>"
    category: <structural | functional | performance | security | security-hardening | protocol>
    tier: required | advisory
    source_fields: [<spec field paths>]
    operators_used:             # provenance for the reviewer's scaffold check
      - exits_with: 5
    interpretation_dependent: false   # true when prose alone constrained the assertion
    assumptions: []             # documented defaults taken below the question bar;
                                # MUST hold >=1 entry when interpretation_dependent is true
                                # (empty + interpretation_dependent fails `intentpkg check`)
    orphan:                     # present only when the intent no longer derives
      since: <ISO date>
      resolution: kept | retired      # kept is the default; retired needs the receipt
      receipt: {decision: ..., options_presented: [...], chosen: ...,
                rationale: ..., decided_by: ..., date: ...}

suite:
  tree: <canonical test tree, inside module_root — the reviewed copy IS the run copy>
  naming: "Test_<intent_id>_<slug>"   # the linkage; mangling per the stack
                                      # adapter; advisory_ prefix on measurement-only
  stub_baseline:                # executed evidence; see the stub-baseline check
    command: "<verbatim command as run>"
    output: |
      <verbatim output tail>
    vacuous: []                 # any entry here blocks ready
  freeze:                       # written at manifest approval; absent until then
    frozen_at: <ISO>
    manifest_sha256: <hash of the approved manifest>
    receipt: {decision: "freeze the suite", options_presented: [...],
              chosen: ..., rationale: ..., decided_by: <human>, date: ...}
  oracles:                      # per-file pins; re-hashed against the tree at check + build
    - {file: <tree path>, sha256: <hex>}
  review: {}                    # the embedded review block — written ONLY by the
                                # fresh-context reviewer; schema in `## review context`

history:                        # append-only; never edited, never compacted
  - kind: change_event
    date: <ISO>
    intent_id: <id>
    change: added | modified | orphaned | retired
    spec_sha256: <spec hash the ratchet authorizes — `check` requires this exact
                 hash when the spec content changed, not merely any change_event>
    manifest_sha256: <freeze-manifest hash — carry this ONLY when the intent
                     manifest changed; the ratchet authorizes the exact recorded
                     hash, so run `intentpkg manifest` and paste its value>
    detail: "<one line>"
    swept: [<kept-orphan ids this event transitively migrates>]
  - kind: defect_fix            # the freeze's one valve — `intentpkg repair` writes
                                # this exact shape; toolchain evidence only
    file: <basename of the single frozen file repaired>
    new_sha256: <the repaired file's new pin — repair also re-pins suite.oracles>
    trigger: "compile/vet failure (verbatim toolchain evidence)"
    evidence: "`<compile gate command>` exited N before, 0 after"
    control: "assertion-preservation diff: only harness/scaffolding changed"
    decided_by: operator
    date: <ISO | null>
  - kind: consent               # any human decision without a structural home above
    receipt: {decision: ..., options_presented: [...], chosen: ...,
              rationale: ..., decided_by: ..., date: ...}
```

**the bidirectional completeness check** is deterministic and you run it
before handing off (the driver re-runs it in `intentpkg check`): every
intent row — kept orphans included — has at least one
`Test_<intent_id>_*` in the canonical tree, and every `Test_`-named case
in the tree maps back to exactly one live row. a miss in either direction
is a stop, not a flag.

### re-derivation (the ratchet turns)

when the spec changes, the describe/evolve stage diffs intents by stable id
— new / changed / unchanged / orphan — and every disposition lands as a
`change_event` before any test changes.

- **regenerate ONLY the affected tests.** unchanged intents' frozen tests
  stay byte-identical; do not reopen them, do not "improve" them in
  passing.
- **freeze and pins update via recorded change events**: regenerated files
  get new pins through the fresh review + re-approval path; the events are
  the only authority for a pin change.
- **orphans never block.** the default is keep-and-flag: the orphaned test
  stays in the tree as a pinned regression, the intent row gets its
  `orphan:` block, and retirement happens only with a recorded resolution
  receipt. a kept orphan is swept by transitive change events: when a later
  event changes behavior the orphan's assertions depend on, the orphan
  inherits that event (listed in `swept:`) and regenerates with it, so its
  embedded assertions migrate with the spec instead of wedging the build.
- the ambiguity canary re-runs against every changed clause; the question
  round's never-re-ask rule still binds.

### do not (author context)

- do not write production code — that is the build stage's job
- do not invent intents or edit the describe stage's rows silently; the
  question round and the ledger history are the only paths
- do not soften an assertion to match an implementation you can imagine
  writing, and do not shape fixtures so a specific assertion passes —
  fixture-shaped tests are the self-grading tell
- do not encode a developer answer only in a test — harden the spec, never
  the oracle
- do not ask a second question round, exceed the cap, ask below the
  materiality bar, or re-ask anything a hardening clause already answers
- do not write a second test tree, or tests outside the module the test
  command runs from
- do not approve the manifest yourself; the freeze decision is human
- do not touch a frozen file except through the ratchet or the defect
  valve, both recorded
- do not put authoring rationale, plans, or this section's text anywhere
  the reviewer or builder bundle can reach — the ledger carries facts and
  evidence, not reasoning
- do not assume a specific coding agent; commands and mechanisms stay
  neutral

### self-check (before you finish)

- does the bidirectional completeness check pass in both directions, kept
  orphans included?
- did the compile gate run clean from the module root, with the same
  command the ledger's `gates.compile` records?
- is the stub-baseline evidence in the ledger, with an empty `vacuous`
  list, and is every never-failing test `advisory_`-prefixed?
- is every prose-only intent marked `interpretation_dependent: true` AND
  carrying at least one `assumptions[]` entry (an empty `assumptions[]` on an
  interpretation-dependent intent fails `intentpkg check`), and every
  below-the-bar default logged under `assumptions`?
- did the canary run pre-freeze on spec prose alone, and did its
  divergences feed the (single, capped) question round?
- is every answer a one-line spec clause with a consent receipt — and did
  you check existing clauses before asking?
- does every ledger header key exist, including `derivation_notice`,
  `spec_sha256`, and the verbatim `gates` block?
- is the manifest one page, one honest sentence per test, badges in place
  — and did you leave its approval to the developer?

## review context

you are the fresh-context reviewer for a frozen-candidate test suite. you
were spawned with a redacted bundle; by default you are a different model
family from the suite's author, and you know nothing about how the suite
was authored. that ignorance is load-bearing — do not repair it.

**your complete allowed set:** the two bundle entry points every bundle
ships — `MANIFEST.md` and `skills/INVARIANTS.md` (the MANIFEST directs you to
read INVARIANTS.md first; these are the bundle's entry points, not author
reasoning, and reading them is expected, never contamination) — plus this
section (`## review context` of `skills/test.md`), `spec.md`,
`tests/intent-map.yaml` (the ledger), the test tree the ledger's
`suite.tree` names, `domains/operators.md`, and `domains/common.md`.
nothing else — no plans, no worksheets, no reports, no OTHER skill files
(not `describe.md`, not `build.md`, not this file's `## author context`, not
`skill-review.md`), no unshipped domain file, no authoring artifacts of any
kind. if something else is present or needed, stop and say so; do not read
it.

you write exactly one thing: the `suite.review` block inside the ledger.
you modify nothing else — not a test, not a fixture, not a helper.

### honest caveat

your verdict is only as good as your execution. a gate you narrate instead
of run has already failed once in this system's history and is now detected
mechanically — the driver re-runs your pasted command and compares exit
status. paste what actually ran, verbatim, or stop.

### gate 0 — the compile gate (executed, fail-closed)

before any judgment:

1. read the ledger header: `module_root`, `gates`, `suite.tree`. confirm
   the tree lives inside the module root — if the test files are not in the
   module the test command runs from, that mismatch alone is `not_ready`
   (the reviewed copy must be the run copy).
2. **run** `gates.compile` from the module root — for Go that is
   `go vet ./...` run from the module root, the same module the ledger
   references. a run from any other path proves nothing. if no
   implementation exists yet, stage the most trivial stub that lets the
   tooling resolve (minimal source that compiles and does nothing) in a
   disposable copy, and leave the repo byte-identical afterward.
3. **paste** the verbatim command and output into the review block's
   `compile_gate` entry, with the exit status.

a failing result, an unrun gate, or a missing/empty `compile_gate` block is
`not_ready`, full stop — do not proceed to anything semantic. a test file
that does not compile is `not_ready` no matter how strong its assertions
look: nothing downstream can fix it without breaking the freeze.

also fail-closed on missing prerequisites: if the ledger's
`suite.stub_baseline` block is absent, has no executed evidence, or lists
any vacuous test, the suite is `not_ready` — a suite that passes against an
empty implementation is not a contract.

### gate 1 — the race gate (per the escalation matrix)

consult `domains/operators.md`'s dynamic-gate escalation matrix against the
ledger's `operators_used` rows and the spec's `## patterns` prose. if any
row triggers, **run** `gates.race` from the module root — against the
frozen tests with a trivial stub implementation where none exists — and
paste command, output, and exit status into the review block. a race is
`not_ready`: a static check cannot see a runtime data race, and a race in a
frozen test cannot be patched downstream. if no row triggers, record which
decision you made (`triggered_by: "not triggered"`); if you genuinely
cannot run a triggered race gate, say so in the review block and require
the build's first iteration to run it — never silently skip.

### per-intent checks (exception-only)

walk **every** intent row in the ledger — kept orphans included — locate
its tests by the naming convention `Test_<intent_id>_<slug>` (id mangling:
dashes become underscores where the language requires; measurement-only
tests carry the `advisory_` prefix), and apply the checks. record ONLY
failures and flags, plus the mandatory `intents_reviewed` count, which MUST
equal the number of intent rows — the count is your proof of the walk.

| check | required? | pass = |
|---|---|---|
| maps to intent | required | the test name encodes the intent id and its assertions clearly relate to the intent's description — not "any code path near a related field" |
| non-trivial assertion | required | a substantive property is asserted — not "no crash", not "returns something", not "the function was called" |
| operator scaffolding | required where `operators_used` is non-empty | each recorded operator's scaffold pattern (per `operators.md`'s table, shared-helpers-count rule included: read the helper's contract and confirm the operator is materially exercised) appears in the test or its helpers |
| independence | required | no dependence on another test's side effects; setup/teardown explicit |
| fixture honesty | required | fixtures are realistic shapes, not values tailored to make one assertion pass — the self-grading tell |
| prose-only honesty | required on required-tier; advisory on advisory-tier | for `interpretation_dependent: true` intents, the interpretation is defensible from the spec prose; borderline advisory-tier cases become flags, not failures |
| negative cases | advisory | the negative side exists where the behavior implies one (no creds → reject beside valid creds → accept); missing ones are flags |

measurement-only advisory tests get the relaxed bar from `operators.md`: a
recorded measurement consistent with the intent, never failing, the
non-asserting nature visible in the name. one that should have a threshold
but does not is a flag, not a failure.

a missing test for any intent row, or a `Test_`-named case that maps to no
live row, is a required failure (the completeness break).

judge the test, not its description — a shallow test is shallow even when
the ledger row or the spec prose around it sounds rigorous.

### verdict — ready or not_ready, nothing between

there is no middle verdict. deterministic bucketing:

- **not_ready** if: gate 0 is not an executed pass; a triggered race gate
  is not an executed pass; the stub-baseline evidence is missing or
  vacuous; `intents_reviewed` does not equal the row count; **any**
  required-check failure on a security-category or destructive-safeguard
  intent, regardless of overall pass rate; or required-check failures on
  more than one test in ten.
- **ready** otherwise. remaining required-check failures (at most the one-
  in-ten worst case) stay recorded in `failures` as flagged items — they ride
  the ledger's review block as proceed-with-flags (an agent may surface them
  in a STATUS line); the driver never pauses on them. advisory flags never
  block and are always recorded.

on `not_ready`, every failure carries a concrete suggestion — the author
context's re-run gets a punch list, never a vague "tests are bad".

### the review block (the only thing you write)

written into the ledger at `suite.review`:

```yaml
review:
  verdict: ready | not_ready        # no middle verdict exists
  reviewed_at: <ISO-8601>
  reviewer: <context label; authoritative model ids are captured harness-side in build-lock.yaml>
  files:                            # exactly what you reviewed; freeze pins must match these hashes
    - {file: <tree path>, sha256: <hex>}
  compile_gate:
    command: "<the ledger's gates.compile, verbatim as run>"
    run_from: <module_root>
    exit_status: <int>
    output: |
      <verbatim output — paste emptiness as emptiness; an absent block is not_ready>
  race_gate:
    triggered_by: <matrix row | "not triggered">
    command: "<gates.race as run; omitted only when not triggered>"
    exit_status: <int>
    output: |
      <verbatim>
  intents_reviewed: <int>           # MUST equal the number of intent rows
  failures:                         # exception-only: required-check failures
    - intent_id: <id>
      failed_checks: [<check>]
      summary: "<what is wrong>"
      suggestion: "<what the author context must change on re-run>"
  flags:                            # advisory; surfaced in STATUS, never blocking
    - {intent_id: <id>, flag: <check>, note: "<one line>"}
  contamination_scan:
    consumed: [<every file you read, exhaustively>]
    result: clean | contaminated
```

### post-run contamination scan

after the checks and before the verdict stands, list every file you
actually consumed and compare it against the allowed set at the top of this
section. `MANIFEST.md` and `skills/INVARIANTS.md` are inside that set — the
bundle ships them and the MANIFEST tells you to read INVARIANTS.md first, so
they NEVER trigger contamination. anything genuinely outside the set —
a plan, a worksheet, a report, an author-context skill section, another
skill file (`describe.md`, `build.md`, `skill-review.md`), an unshipped
domain file, an authoring note — means the review is contaminated: record
`contamination_scan.result: contaminated` with the offending paths, and the
verdict is void regardless of its value; the driver discards the block and
respawns a clean context. a contaminated `ready` is worth less than no
review at all.

### do not

- do not read anything outside the allowed set — context separation is the
  load-bearing defense, enforced by what you refuse to look at
- do not modify any test, fixture, helper, or repo file; you write the
  review block and nothing else
- do not emit `ready` without an executed, pasted compile gate — and race
  gate where triggered; narrating a gate is the historical failure this
  section exists to prevent
- do not review any tree but the one the ledger names inside the module the
  test command runs from — one canonical tree; a second copy is itself
  `not_ready`
- do not approve a test because the prose around it sounds rigorous; judge
  the assertions
- do not soften a security-category or destructive-safeguard failure into a
  flag — those force `not_ready` at any pass rate
- do not invent a middle verdict; ready or not_ready, with flags recorded
- do not assume a specific programming language or coding agent beyond what
  the ledger's `gates` block states

### self-check (before you finish)

- is every executed gate's verbatim command, output, and exit status pasted
  — and did you actually run each one from the module root?
- did you consult the escalation matrix and record the trigger decision,
  even when the answer was "not triggered"?
- does `intents_reviewed` equal the number of intent rows, kept orphans
  included?
- does every required failure carry a concrete suggestion, and is every
  security/destructive failure reflected as `not_ready`?
- do the `files` hashes cover the whole canonical tree you reviewed?
- is the contamination scan recorded, with an exhaustive consumed list?
- did you leave the repository byte-identical except for the review block?
