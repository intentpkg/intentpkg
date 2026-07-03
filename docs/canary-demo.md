# Ambiguity canary — demonstration (2026-06-14)

The TEST stage's **ambiguity canary** is a cheap, non-author model that answers
oracle-shaped probes from a spec's **prose alone** (no tests, no implementation).
Where its answer *diverges* from a reasonable reading, the materiality rule fires
a question; where it *converges*, the documented default stands and is logged as
an `assumptions[]` entry on the intent (now a mechanical `intentpkg check` gate
for every `interpretation_dependent` intent).

These are two real runs (Haiku, spec-prose-only). They show the canary doing both
jobs: staying quiet on precise prose, and flagging genuinely ambiguous prose.

## Run A — a precise spec converges (no question fires)

Subject: `trials/httpd/spec.md`. Probes: the `DELETE /kv/{key}` safeguard, and
`POST /batch` partial-miss behavior.

> **DELETE** → "200, body `{"key":...,"deleted":true,"warning":"irreversible"}`,
> immediate deletion, no prompt. **UNAMBIGUOUS** — the spec explicitly states the
> warning-field-no-prompt safeguard."
> **/batch** → "absent keys yield `null` in `results`, not omitted. **UNAMBIGUOUS**."

Both converge with the frozen assertions (`httpd-functional-006`, `-008`). No
question is warranted; the default is logged as the intents' `assumptions[]`,
with the canary run cited as provenance.

## Run B — a vague spec diverges (a question would fire)

Subject: a deliberately vague variant whose entire DELETE spec is *"Removes the
key. This is a destructive operation, so the service handles it carefully."*

> **Verdict: SIGNIFICANTLY DIVERGES.** Three defensible implementations:
> 1. immediate destructive delete → `204 No Content` / `404` if missing;
> 2. soft/staged delete → `200 {"status":"deletion_pending"}` + a confirm step;
> 3. idempotent with a confirmation body → `200 {"deleted":true|false,...}`.
> "Unambiguous on *what* happens (the key is removed) but diverges wildly on *how
> the API signals it and whether consent is required*."

This is exactly the materiality trigger — *two plausible interpretations produce
different tests* — so a batched, capped, multiple-choice question fires; the
answer is written back as a one-line spec hardening clause (harden the spec, never
the oracle) and the question is never re-asked.

## What is mechanical vs. what is judgment

- **Mechanical (gated):** every `interpretation_dependent` intent must carry a
  non-empty `assumptions[]` (or an answered-question receipt). Enforced by
  `intentpkg check`; probed in the regression suite.
- **Judgment (the canary + the question text):** an LLM call, non-deterministic,
  so it is demonstrated here rather than pinned as a deterministic gate. Reproduce
  with any cheap model over `spec.md` alone.
