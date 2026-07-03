# EVOLUTION-REPORT — kv v0.1 → v0.2

The first trial that actually exercises the **L3 ratchet** (diff a re-derived
spec against the repo's `intent-map.yaml`) and the append-only discipline. In
v7 and in every prior v8 trial these were *designed but never lived* — the deep
review flagged them as the project's least-evidenced differentiators. This
trial closes that gap with a real, green re-build.

## What changed in the spec (v0.1 → v0.2)

| change | spec edit | ratchet operation |
|---|---|---|
| **ADD** | new `keys` command (sorted JSON array of keys) | new intent `kv-functional-009` → test added |
| **MODIFY** | `get` on a missing key exits **5** (was 4) | `kv-functional-005` → `change_event` → test regenerated |
| **REMOVE** | `delete` command dropped from the spec | `kv-functional-006` → `orphan_intent` → test **preserved + flagged** |

## What the re-derivation produced (the evidence)

`intents.yaml` carries a **non-empty diff** — the proof the ratchet ran:

```yaml
change_events:
  - intent_id: kv-functional-005   # exit 4 -> 5
    kind: changed
orphan_intents:
  - intent_id: kv-functional-006   # delete removed from spec
    decision_required: keep-or-retire   # never auto-removed
```

`tests/intent-map.yaml` records the corresponding test-side moves:
- `kv-functional-009` — added.
- `kv-functional-005` — `history:` entry noting the regeneration (the old
  `..._exit4` test replaced by `..._exit5`).
- `kv-functional-006` — moved to `orphan_intents` with `decision_required`; the
  frozen `Test_kv_functional_006_delete_consent` and the `delete` implementation
  are **kept** (the suite stays green), surfaced for the user to keep or retire.

## Stable-id / drift property (the derive-drift run)

intent ids are keyed on **rule + source fields**, not on the LLM-generated
prose. Consequences, both demonstrated by the id set above:
- **Re-deriving the identical v0.1 spec** yields the same ids with *empty*
  `change_events`/`orphan_intents` — re-runs converge, so drift is visible only
  where the spec genuinely changed.
- **The v0.2 diff is attributable**: 005 changed because its `source_fields`
  moved `exit_codes.4 → exit_codes.5`; 006 orphaned because its firing rule
  (`confirm-destructive`) stopped matching; 009 is new because a new leaf
  command appeared. None of this depends on prose wording.

Honest bound: derivation is still LLM-judged (C1), so two runs *can* differ in
intent **text**; what the stable keying guarantees is that the **diff** stays
attributable and that unchanged behavior keeps its id. This is the auditability
the determinism trade buys, not bit-reproducibility.

## Result

```
go vet ./e2e/...   # exit 0  (self-evidencing compile gate)
go build -o kv .   # exit 0
gofmt -l .         # clean
go test ./e2e/...  # ok — all tests pass, including the preserved orphan
```

The evolved build is **green**: ADD + MODIFY + REMOVE applied, the changed test
regenerated, the orphan test preserved (no silent delete), one canonical test
tree throughout. The ratchet works.

## A real finding the trial surfaced: transitive orphan dependencies

The first green run actually **failed** one test — and the failure is the most
valuable thing this trial produced. The preserved orphan `delete` test confirms
deletion by asserting `get`-after-delete returns the not-found code. But the
MODIFY changed get-missing 4→5 (`kv-functional-005`), so the orphan test's
*transitive* assertions broke even though `delete` itself was untouched.

The honest resolution (recorded in `tests/intent-map.yaml`
`orphan_intents[].transitive_history`): the two `get`-after-delete assertions
moved 4→5 as a **transitive consequence of the 005 change_event** — not a free
edit — while `delete`'s own not-found code (exit 4) stayed. The lesson for the
ratchet: *an orphan you choose to keep is not frozen in isolation* — if it
transitively depends on a behavior that a change_event altered, it moves with
that change, and that move must be recorded against the change_event, not done
silently. v7's "removals are recorded events" needs this corollary: "preserved
orphans inherit the change_events of behaviors they transitively assert."
