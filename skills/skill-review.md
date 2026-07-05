---
name: skill-review
version: 2.0.1   # 2.0.1: doc-honesty — dropped the phantom `--strict` pause claim (the driver has no such flag and never pauses); 2.0.0: scope change — hook-fired meta-gate on any skills/ or domains/ diff (including this file); proceed-or-stop verdict as PR comment / commit trailer; no committed skill-review.yaml
description: The meta-gate on the product's program text. Runs (CI/regression-enforced; an automatic git hook is roadmap) on any diff under skills/ or domains/ — including this file itself — in a fresh context, by default a different model family from the editor. Checks version bumps, each stage skill's I/O contract, the cross-stage invariants in skills/INVARIANTS.md, and (load-bearing) a machine-captured green run of the regression suite; corpus edits additionally pass the identifier-preservation check. Verdict is proceed-or-stop, landed as a PR comment or commit trailer with the pasted output inline.
---

# skill-review

the skills are the product's program text, and a prompt has no type
checker — so this review must run on **any diff under `skills/` or
`domains/`**. it is CI-shaped, not memory-shaped: no human remembers to
run it — CI and the regression suite enforce it (an automatic git hook is
roadmap; today it is CI-wired and run as a fresh-context review). the review runs in a **fresh context**,
structurally separate from whoever wrote the edit, by default a
different model family — which is also what closes the self-reference
gap: when the diff touches `skill-review.md` itself, the reviewer is
still not the editor, so this file cannot quietly weaken its own gate.

scope: any file in `skills/` or `domains/`, **including this file
itself**.

## honest caveat (read first)

this gate does not prove a skill is a *good* prompt — only that an edit
did not break a contract, an invariant, or the regression suite. prompt
quality is judged by the green bundles the skills go on to produce. so
the regression run is the load-bearing check, and it is only as strong
as its fixture library: a prose regression no fixture exercises can
pass this review. when one escapes, the fix is a new fixture, not a
longer checklist here.

fresh-context, different-family review is the strongest cheap defense,
not a perfect one — two contexts from one family share priors. take the
cross-family default whenever the budget allows.

## inputs

- the diff, and the **whole** of every touched file — a local edit can
  contradict a paragraph it never touches
- `skills/INVARIANTS.md` — the single statement of the cross-stage
  invariants the stage skills reference
- the regression harness at `regression/run.sh`
- for `domains/` edits: the prior version of each touched file (the
  identifier-preservation check diffs against it)

do not read the editor's session, plans, or rationale — the fresh
context is the point.

## the checks

| check | applies to | pass = |
|---|---|---|
| **version bumped** | every touched skill | frontmatter `version:` bumped on each touched skill file |
| **I/O contract preserved** | skill edits | each stage skill's inputs, outputs, artifacts, and gates are unchanged — or the change is reflected on every side of the boundary that consumes them |
| **invariants intact** | every diff | nothing in the diff contradicts `skills/INVARIANTS.md`; invariants stay referenced, never restated — a fresh hand-synced copy is itself a failure |
| **regression green, machine-captured** | every diff | `regression/run.sh` executed in this context; verbatim output captured and pasted into the verdict. a verdict without pasted green output is not a review |
| **identifier preservation** | `domains/` edits | every rule name and field path from the prior version appears verbatim in the new one (stable intent ids key on them) — the acceptance regime of `intentpkg.html#domain-corpus` |

## steps

1. **read the diff, then the whole files.** classify what changed —
   stage contract, invariant-adjacent prose, corpus rules, caveat text.
   a hunk can look cosmetic while contradicting a distant paragraph;
   reading only the hunk is how that ships.

2. **run the checklist** per touched file: pass or stop, one-line
   justification each. a touched skill with no `version:` bump stops.

3. **trace the contracts.** for any changed input, output, artifact, or
   gate, open the skill on the other side of the boundary and confirm
   both sides still agree — describe's outputs are test's inputs;
   test's frozen artifacts and evidenced review block are build's
   preconditions. check invariant claims against `skills/INVARIANTS.md`
   itself, never against remembered or restated copies.

4. **run the regression suite — the load-bearing gate.** execute
   `regression/run.sh` and capture its output mechanically (tee or
   redirect — never retype, never summarize from memory). every golden
   must stay green and every negative fixture must stay rejected. an
   edit that turns any case red stops, regardless of how clean the
   prose reads. narrating this step instead of running it is the exact
   failure class the negative-fixture library exists to catch.

5. **for `domains/` edits, run the identifier-preservation check.**
   extract every rule name and field path from the prior version and
   confirm each appears verbatim in the new one — a deterministic
   text-level check, its command and output captured like any other
   gate. never substitute a re-derive-and-compare: derivation is
   declaredly non-deterministic, so a stochastic check proves nothing
   about preservation. a missing or respelled identifier stops the
   review; retiring one is a migration with its own recorded decision,
   not a corpus edit. corpus acceptance also includes a cross-model
   cell re-run per `intentpkg.html#domain-corpus` — confirm it ran, or
   stop.

6. **verdict: proceed or stop.** there is no middle tier. findings that
   break no contract become **flagged items recorded in the verdict**
   (and surfaced in STATUS) — the change proceeds with them on the
   record; nothing pauses on a flag (this review runs as CI, not an
   interactive gate). a failed check, a red regression case, or missing
   evidence stops the change. if a human overrides a stop, that is
   their call to make, and it lands as a consent receipt
   (`{decision, options_presented, chosen, rationale, decided_by,
   date}`) beside the verdict — recorded once, never re-asked.

## where the verdict lands

a PR comment or commit trailer with the evidence inline. there is no
committed `skill-review.yaml`:

```
skill-review: proceed | stop
reviewed: <each touched file; old -> new version for skills>
reviewer: <fresh context; model family relative to the editor's>
flags: <flagged items proceeding on record, or none>

regression:
  command: regression/run.sh
  output: |
    <verbatim machine-captured output>

identifier_preservation:   # domains/ edits only
  command: <the check actually run>
  output: |
    <verbatim output>
```

## do not

- do not review your own edit — the review runs in a fresh context; if you
  authored the diff, you are the wrong context to verdict it
- do not approve a touched skill without a frontmatter `version:` bump
- do not emit `proceed` without pasted, machine-captured regression
  output — a narrated suite is the same failure class as a narrated
  compile gate
- do not use a middle verdict — there is no needs_work tier anywhere;
  proceed with recorded flags, or stop with a reason
- do not write or commit a `skill-review.yaml`
- do not police invariants by comparing prose copies across skills —
  `skills/INVARIANTS.md` is the single source, and a duplicate copy is
  the bug, not the reference
- do not accept a corpus edit that drops or respells a rule name or
  field path, however reasonable the rename looks — frozen identifiers
  are what stable intent ids key on
- do not skip the review because the diff is "just this file" —
  `skill-review.md` is inside the scope of its own gate
- do not assume a specific programming language or coding agent

## self-check (before you finish)

- did `regression/run.sh` actually run in this context, and is its
  output pasted into the verdict mechanically, not from memory?
- did every touched skill get a version-bump verdict, and every touched
  file a verdict on every applicable check?
- did you read the whole of each touched file, not just the hunks?
- for `domains/` edits: did the identifier-preservation command run,
  with its command and output captured?
- is the verdict exactly `proceed` or `stop` — with any flagged items
  recorded rather than silently waved through?
- did the verdict land as a PR comment or commit trailer, with no
  `skill-review.yaml` written anywhere?
