---
name: describe
version: 1.0.2   # 1.0.2: doc-honesty — ledger_format:1 + provenance in the seed, category `protocol` (matches test.md/corpus), dropped phantom `--strict`/driver-renders-STATUS claims; 1.0.1: ledger schema reconciled with test.md + driver (spec_sha256, history/kind)
description: Stage 1 of the intentpkg pipeline — survey an existing repo, classify its domain, author spec.md, walk the security floor, enumerate the intents that seed the ledger, run the extraction-fidelity round-trip against the original code, and batch every developer question into one round. Absorbs the former extract-spec, evaluate, and derive skills into a single DESCRIBE stage.
---

# describe

stage 1. you point it at an existing repo; it produces the two things every
later stage consumes:

- `spec.md` — the only file the developer reads or edits: frontmatter (with
  the `evaluated:` stamp), structured field sections, `## patterns` prose,
  and an `## extraction-notes` appendix of durable residue
- `tests/intent-map.yaml` — the single ledger, seeded with the intent list

it does **not** author the frozen suite (TEST does), and it writes no
implementation code (BUILD does). the candidate suite it generates for the
fidelity round-trip is a worksheet under `.intentpkg/`, never the contract.
the developer's contact surface: veto the domain only if flagged ambiguous,
answer one batched multiple-choice round, skim the spec and the security
triage queue. minutes, at most five decisions.

## honest caveat (read first)

extraction is lossy and heuristic — the spec captures behavioral intent, not
implementation, and two runs may produce slightly different specs. intent
derivation is LLM judgment, not a deterministic function of the spec: drift
across runs is real, made auditable (not eliminated) by stable intent ids and
the ledger. the admission lives in the ledger as **one header key**
(`derivation_notice: llm-judged`), never a paragraph. the floor walk is triage, not
an audit — the agent supplement on top of the frozen floor is
non-deterministic and bounded by your training cutoff. fidelity is a
measurement, not an attestation, and its publication threshold is
uncalibrated. make every lossy part visible rather than hiding it.

## inputs

- the target repo, **read-only** — source, tests, docs, dependency manifests,
  config. you never edit target source in this stage.
- `domains/common.md` — shared rules, the security-floor preamble, the
  anti-injection rule, the bundle inclusion model
- `domains/operators.md` — the closed operator vocabulary, the deterministic
  always-emit rules, annotation syntax, the escalation matrix
- `domains/<domain>.md` — the confirmed domain's `## floor`, `## rules`, and
  `## extraction` sections
- `domains/_stacks/<lang>.md` — gate commands, canonical test tree, test
  naming, for the fidelity round-trip
- on re-description: the repo's existing `spec.md` and `tests/intent-map.yaml`

## verdicts

proceed-or-stop only — there is **no needs_work tier**. exactly one hard stop
exists in this stage: a missing **required** security-floor item refuses
publication, fail-closed. everything else proceeds with flagged items
recorded in STATUS — the driver never pauses at a flag; pacing is the agent
runtime's. a verdict either proceeds (with recorded flags) or stops with a
reason.

every human decision this stage routes lands as a consent receipt —
`{decision, options_presented, chosen, rationale, decided_by, date}` — in
the owning artifact (gap rulings and the domain call in the spec's
`## extraction-notes`; triage dispositions in the ledger's triage block).
a recorded answer is **never re-asked**, across runs and model swaps: check
existing receipts before adding any question to the round.

## steps

1. **survey the repo.** find the entry point and map the whole behavioral
   surface: commands and subcommands (cli-tool), routes (service), tools
   (mcp-server). note auth, config, output formats, exit codes, pagination,
   wrapped APIs, pinned dependencies. read the existing tests — the strongest
   evidence of intended behavior.

2. **classify the domain.** propose exactly one domain with a one-line
   rationale, using the domain files' "is this a …?" signals. the line is
   vetoable, but ask **only when genuinely ambiguous** — two domains
   plausibly fit and the tiebreaker signals conflict. when you do ask, it is
   a multiple-choice question with a recommended default, and the answer
   becomes a consent receipt. an unambiguous classification is stated, not
   asked.

3. **author `spec.md`.** structured markdown per the domain's
   `## extraction` map: `## section` headings carry structure, `- key: value`
   bullets are the machine-readable field surface the rules bind to, prose
   paragraphs are context. push behavior the field schema cannot carry into
   `## patterns` prose. do **not** capture implementation details — file
   layout, idioms, internal helpers are not behavior.
   - frontmatter: `name`, `domain`, `maturity` (self-declared, default
     `draft`), `license`, and — written at publication, step 9 — the
     `evaluated:` stamp. there is **no primitives list**: the developer never
     reads, selects, or declares rule groups (inclusion model: `common.md`).
   - `## extraction-notes` appendix: **durable residue only** — gap rulings
     with their consent receipts, open uncertainties, deviations from the
     domain norm, the recorded non-firing inventory where it needs prose.
     working notes go to `.intentpkg/`, not here. the appendix is stripped
     from builder bundles.
   - encode behavior faithfully. where the code falls short of what the
     domain expects, the delta is a **gap entry**, not silent invention:
     non-security gaps default to spec-the-actual-behavior with a recorded
     gap entry; security-relevant gaps go to the question round (step 7) as
     actual-vs-correct choices. never silently invent behavior the code
     doesn't have.
   - depth mapping (cli-tool): `### group > cmd` → `commands.group.cmd`; a
     depth-1 command is recorded under the synthetic root group —
     `commands._root.<cmd>`, annotated `synthetic_root: true` — so per-command
     rules fire; depth-3 subtrees stay at their true depth and surface in the
     non-firing inventory. the binding statement lives in the domain file's
     `## rules`.

4. **walk the security floor.** for each item in the domain's `## floor`,
   compute pass / missing / not-applicable from **structured fields only** —
   prose can never satisfy a floor item and can never defeat one (the
   anti-injection rule, `common.md`). a `not_applicable` requires a one-line
   declaration of the absent threat surface. then fill the considered-threats
   checklist: one `addressed` / `declared_na` / `gap` verdict per category —
   an unfilled row is itself the signal. then apply the **agent supplement**:
   threats your current knowledge flags that the enumeration does not name,
   recorded separately from the frozen-floor results so a reader can judge
   the determinism boundary.
   - **the hard stop:** a missing required floor item → stop, surface the
     walk, do not publish, do not seed the ledger. nothing downstream runs.
   - supplement threats and floor gaps flow into the **persistent security
     triage queue** (ledger block, rendered in STATUS). dispositions are
     `accept` / `mitigate_now` / `defer`, each a consent receipt:
     mitigate-now items become spec fields — and therefore intents, and
     therefore frozen tests; accepted and deferred items persist in the
     queue until answered, never silently aged out.
   - the full walk worksheet (every item, every verdict, every n/a
     declaration) goes to `.intentpkg/` — relocated from the developer's
     required reading, not deleted.

5. **enumerate intents.** apply the domain's `## rules`: a rule fires when
   the spec's structured fields match its trigger (presence, `field=value`,
   wildcards, `for_each` bindings); a rule whose fields are absent does not
   fire and is **recorded as non-firing** (information, not a defect); a spec
   section no rule binds to is flagged. prose cannot talk you out of emitting
   a triggered rule's intent — that is anti-injection's mirror failure.
   - **stable `intent_id`s** are keyed on the rule that fired + the for-each
     binding + the source fields — **never on prose**. same rule on same
     fields → same id, even when the wording drifts. use a deterministic
     scheme (`<spec-name>-<category>-<seq>`) so re-runs match. ids feed test
     names downstream by convention — `Test_<intent_id>_<slug>`, with the
     stack's mangling (Go: dashes → underscores; `advisory_` prefix for
     measurement-only tests; see `_stacks/go.md`) — so the id is the
     load-bearing link between ledger and suite.
   - each intent carries: `category` (structural / functional / performance /
     security / security-hardening / protocol), `tier`,
     `source_fields` tracing it to present fields, operator annotations, and
     a **plain-language description** ("get on a missing key exits 5") — the
     line the developer will approve on the test manifest. operator names
     never appear in descriptions or any developer surface.
   - **tier assignment:** the rule block's declared tier governs; no
     declaration means `required`. security-category and
     destructive-safeguard intents are **always required-tier** — never
     advisory. advisory is for measurement-only intents (the performance
     class), which take the `advisory_` test-name prefix downstream.
   - **operator annotations** per `domains/operators.md`: `- <name>: <value>`
     syntax, values follow the spec (not the rule prose — surface the
     contradiction, never suppress the rule), and the **deterministic
     always-emit rules must fire** — `destructive: true` →
     `is_destructive(<reversibility>)` (plus `blocks_on(stdin)` for an
     interactive client), `interactive: true` → `blocks_on(stdin)`,
     auth-error intents → `exits_with`/`responds_with` plus `requires_auth`,
     `paginated: true` → `produces(<format>)`, and the `writes_to` prose
     signals. beyond that table, emission is judgment; absence of an
     operator means "fall back to prose interpretation", and prose-only
     intents are marked `interpretation_dependent: true`. never invent an
     operator outside the closed vocabulary.

6. **the extraction fidelity round-trip.** prove the spec describes the code
   you read, before anyone freezes tests against it.
   - generate a **candidate suite** from the intent list, following the
     stack adapter's conventions (canonical tree shape, naming, gates) so
     TEST inherits the idiom. stage it in a scratch copy of the target under
     `.intentpkg/` — never dirty the target tree.
   - run the stack's compile gate from the scratch module root (Go:
     `go vet ./...` — the form in `_stacks/go.md`), then the suite, against
     the **original** code. gates are **executed, never narrated**: paste the
     verbatim command and output as evidence. an unrun or unpasted gate
     fails closed.
   - partition every failure: **extraction error** (the spec mis-describes
     the original — fix the spec, regenerate the affected candidates, re-run)
     or **confirmed gap** (the original genuinely lacks the behavior — record
     the gap entry; security-relevant ones join the question round).
   - publication requires **zero unresolved extraction errors**. the fidelity
     score (candidates passing against the original, with recorded gaps
     excluded as known deltas) is recorded in the ledger with its evidence;
     the numeric threshold is uncalibrated, so a weak score is a recorded
     flag — proceed-with-flag; nothing pauses the run.

7. **the batched question round.** exactly one round, 0–5 questions, each
   multiple-choice with a recommended default. ask only what clears the
   materiality bar: the answer changes what a frozen assertion will say, the
   behavior is security- or destructive-tier, or two plausible readings
   produce different tests. the batch collects every source — security
   gaps from the floor walk and extraction deltas (presented as
   actual-vs-correct-behavior choices), fidelity-confirmed gaps, the
   ambiguous-domain veto if it arose. everything below the bar takes the
   documented default — non-security gaps default to actual-behavior with a
   recorded gap entry — logged as an assumption. every answer becomes a
   consent receipt plus, where it changes behavior, a spec field or a
   one-line clause; an answered question is never asked again. plain
   language only: a question may say "must prompt before delete", never an
   operator name.

8. **seed the ledger.** write `tests/intent-map.yaml` — the single ledger; no
   `evaluation.yaml`, no `intents.yaml`, no separate extraction-notes file is
   committed. seed shape (TEST appends oracle pins, the review block, and
   the freeze receipt later):

   the keys below are the single ledger schema TEST and the driver also use —
   `ledger_format`, `spec_sha256`, `provenance`, `derivation_notice`, and one
   append-only `history:` list keyed by `kind:` (the ratchet reads exactly
   these; do not invent variants):

   ```yaml
   ledger_format: 1             # explicit schema version — makes the driver read
                                # this as a new-format ledger instead of key-sniffing
                                # it (never let it fall through to the legacy path)
   spec: spec.md
   spec_sha256: <content hash of spec.md at seeding>   # the ratchet anchor
   domain: <cli-tool | service | mcp-server>
   stack: <language — names the domains/_stacks/<lang>.md adapter>
   module_root: <path the test command and gates will run from>
   gates:                       # copied from the stack adapter, so a context that
     compile: "go vet ./..."    # cannot read the adapter still runs the right commands
     race: "go test -race ./..."
     test: "go test ./e2e/..."
   derivation_notice: llm-judged   # the C1 admission — one key, not a paragraph

   # provenance + fidelity — pick the ONE path that matches how this spec was
   # produced. `intentpkg check` arms the fidelity gate when `provenance:
   # extracted` OR the fidelity block carries a `candidate_total`, and skips a
   # note-only block. mismatch the path and the gate either misfires or is skipped.
   #
   # EXTRACTION path (this stage's default — spec derived from existing code, the
   # step-6 round-trip really ran): emit `provenance: extracted` and a full
   # fidelity block. `check` requires all four and cross-checks the arithmetic:
   provenance: extracted
   fidelity:
     candidate_total: <n>       # positive int; passed + confirmed_gaps must equal it
     passed: <n>
     confirmed_gaps: <n>
     run_at: <date>
     evidence: |
       $ <verbatim gate + test commands and output tail>
   #
   # FORWARD-BUILD path (spec authored, no code to round-trip): set
   # `provenance: authored` (or omit `provenance:` entirely) and keep a note-only
   # fidelity block — DO NOT emit `candidate_total`, or the gate arms and fails:
   #   provenance: authored
   #   fidelity:
   #     note: "spec-authored; no extraction round-trip"

   intents:
     - id: <spec-name>-<category>-<seq>
       description: "<plain-language test description>"
       category: <category>
       tier: required | advisory
       source_fields: [<field paths>]
       operators_used:        # omit when none — absence is "no claim"
         - exits_with: 5
       interpretation_dependent: false
       fired_from: { group: <rule group>, rule: <frozen rule name> }
       # an `orphan:` block is added here (not a top-level list) when an intent
       # stops deriving — keep-and-flag; see re-description below

   non_firing_rules:
     - { group: <rule group>, rule: <name>, reason: "<absent field path>" }

   security_triage:
     - threat: "<plain-language threat>"
       source: floor | supplement
       disposition: open | accept | mitigate_now | defer
       receipt: { decision, options_presented, chosen, rationale, decided_by, date }

   history: []   # append-only; change_event / consent / defect_fix entries keyed
                 # by `kind:` — re-description and every recorded decision append here
   ```

9. **stamp and publish.** write the `evaluated:` stamp into the spec
   frontmatter and emit the one-line DESCRIBE verdict for STATUS (STATUS.md
   is an OPTIONAL agent-written surface — the driver renders nothing; if you
   keep one, you write and maintain the line yourself):

   ```yaml
   evaluated:
     result: proceed | proceed-with-flags
     floor: { version: <domain floor-version>, hash: <content hash of the domain file's "## floor" section> }
     model: <model id as recorded by the harness/driver — never self-reported>
     date: <ISO-8601>
   ```

   a stopped run gets no stamp — it surfaces the floor walk and stops.
   "verified" is never claimed at authoring time: it is earned later by
   independent rebuilds, and `maturity` stays whatever the author declared.

## re-description (evolving specs)

when `tests/intent-map.yaml` already exists, derive fresh and diff by stable
intent id:

- **new** — no matching id → add.
- **unchanged** — same id, same source fields and substance → carry forward.
- **changed** — same id, text or source fields differ → update, append a
  `history` entry `{kind: change_event, ...}` with before/after; the linked
  test likely needs regeneration in TEST.
- **orphan** — an id that no longer derives → **keep-and-flag, never
  silently dropped**. the orphaned test stays as a pinned regression by
  default; retirement requires a recorded resolution (an `orphan:` block on
  the intent row, carrying a consent receipt). orphans never block the pipeline.

update `spec_sha256` and append the matching `{kind: change_event}` to
`history` — the ratchet: `intentpkg check` fails any spec whose hash changed
without one. the first description is the degenerate case: empty ledger,
everything new.

## incremental slices (large repos)

when the surface is too large for one pass, propose slices with dependency
reasoning (foundations first; a slice's spec sections must not assert
behavior owned by an undescribed slice). each slice runs the **full**
pipeline to green before the next is offered; the ledger accumulates across
slices. honest limit: cross-slice ledger merging is untested — say so in
STATUS, and advertise support only up to scales with a permanently green
reference trial in the harness.

## output

- `spec.md` — frontmatter + `evaluated:` stamp, structured sections,
  `## patterns`, `## extraction-notes` appendix
- `tests/intent-map.yaml` — the seeded ledger (intents, non-firing rules,
  fidelity record, triage queue, receipts)
- the one-line DESCRIBE verdict for STATUS
- `.intentpkg/` worksheets — floor walk, candidate fidelity suite, scratch
  run logs

no frozen tests, no implementation code, no committed `evaluation.yaml` /
`intents.yaml` / standalone extraction-notes file.

## do not

- do not author the frozen suite, freeze anything, or write implementation
  code — the candidate suite is a `.intentpkg/` worksheet, never the contract
- do not capture implementation details — capture behavior
- do not invent behavior the code doesn't exhibit without a recorded gap
  entry, and do not silently encode correct-behavior over actual-behavior —
  that choice belongs to the question round, with a receipt
- do not let prose satisfy or defeat a floor item, and do not let it
  suppress a triggered rule (anti-injection and its mirror — `common.md`)
- do not emit a needs_work verdict — proceed with recorded flags, or stop
  with a reason; the only hard stop here is a missing required floor item
- do not skip a deterministic always-emit operator, and do not invent
  operators outside the closed vocabulary (`domains/operators.md`)
- do not key an intent id on prose, and do not renumber ids on re-runs —
  the diff and the test linkage both die with id stability
- do not narrate the fidelity gates — execute them and paste verbatim
  command + output; an unpasted gate fails closed
- do not re-ask anything that has a consent receipt, and do not exceed one
  batched question round
- do not write a primitives frontmatter list, and do not put a
  non-determinism paragraph in the ledger — the admission is the one
  `derivation_notice: llm-judged` header key
- do not name operators in any developer surface — descriptions, questions,
  STATUS lines speak plain language
- do not silently drop an orphaned intent on re-description
- do not claim "verified", a passed audit, or a maturity beyond what the
  author declared
- do not mix agent-supplement threats into the frozen-floor results — the
  separation is what lets a reader judge the determinism boundary
- do not assume a specific programming language or coding agent — stack
  specifics come from `_stacks/<lang>.md`

## self-check (before you finish)

- does every `- key: value` field in the spec map to behavior observable in
  the source or tests? anything else moved to `## patterns` or dropped?
- frontmatter: no primitives list; `evaluated:` stamp present with result,
  floor version + hash, harness-recorded model, date?
- floor computed from structured fields only; every considered-threats row
  filled; every `not_applicable` carrying its one-line absence declaration;
  supplement recorded separately from floor results?
- if a required floor item is missing, did you stop — no stamp, no ledger
  seed, no downstream?
- every triage item dispositioned or left explicitly open in the queue —
  and every mitigate-now landed as a spec field?
- every intent: stable id keyed on rule + source fields, plain-language
  description, tier (security/destructive = required), `source_fields`
  tracing to present fields?
- deterministic-emission audit: any `destructive: true`, `interactive:
  true`, auth-error, or `paginated: true` field with no matching operator
  anywhere in the ledger is an emission failure — fix it
- depth-1 commands under `commands._root.<cmd>` with `synthetic_root: true`;
  depth-3 subtrees in the recorded non-firing inventory; non-firing rules
  recorded with reasons?
- fidelity round-trip executed from the module root with verbatim evidence
  pasted; failures partitioned; zero unresolved extraction errors; score and
  any weak-score flag recorded?
- one question round only, capped, defaults recommended, every answer a
  receipt in its owning artifact, nothing re-asked?
- ledger header carries `ledger_format: 1`, `spec_sha256`,
  `derivation_notice: llm-judged`, and a `provenance:` that matches the path
  taken (`extracted` with a full fidelity block, or `authored`/omitted with a
  note-only one — never `candidate_total` on the forward-build path)?
- on re-description: a real new/changed/unchanged/orphan diff, every orphan
  keep-and-flag, `spec_sha256` updated with a matching `{kind: change_event}` in `history`?
- could a builder with only `spec.md` and the ledger — never your code —
  rebuild the same behavioral surface? whatever they'd miss is what you
  dropped; record it in `## extraction-notes` so the loss is visible, not
  silent.
