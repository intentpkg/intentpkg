#!/usr/bin/env bash
# regression/run.sh — the skill-QA harness. A prompt has no type checker, so the
# skills get an executable regression suite instead: golden bundles that must
# keep producing a passing build, and negative fixtures the gates must keep
# rejecting. This is the standing answer to "skill quality assurance".
#
# Manifest-driven: the case list is the GOLDENS / XMODEL / NEGATIVE arrays below.
# A listed trial directory that is missing FAILS the suite (no silent skips).
# All diagnostics tee to regression/last-run.log; the tail prints on any failure.
# The suite's "N passed, M failed" line is the source of truth for counts —
# nothing in prose hand-maintains them.
#
# Usage:  regression/run.sh
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOG="$ROOT/regression/last-run.log"
: > "$LOG"
pass=0; fail=0; fail_names=()

skip=0; skip_names=()
say()  { printf '%s\n' "$*"; }
logc() { printf '\n### %s\n' "$*" >>"$LOG"; }                 # section header in the log
run()  { echo "+ $*" >>"$LOG"; "$@" >>"$LOG" 2>&1; }          # run, capturing to the log
ok()   { pass=$((pass+1)); say "  PASS  $1"; }
bad()  { fail=$((fail+1)); fail_names+=("$1"); say "  FAIL  $1 — $2"; }
skp()  { skip=$((skip+1)); skip_names+=("$1"); say "  SKIP  $1 — $2"; }  # visible, never silent

say "== intentpkg skill-QA regression =="

# Build the Go driver once; every driver invocation below uses this binary
# (the driver is a single stdlib-only Go binary — no interpreter required).
IPKG="$ROOT/intentpkg"
logc "build go driver"
if ! ( cd "$ROOT" && go build -o "$IPKG" . ) >>"$LOG" 2>&1; then
  say "  FAIL  go-build (could not build the intentpkg binary; see $LOG)"; exit 1
fi

# ── driver self-tests: direct unit + conformance tests of the Go driver (the
# YAML-subset parser, the manifest renderer, and the byte-faithful oracle cells
# that reproduce each frozen manifest_sha256). They pin its fragile,
# judgment-free core without needing a trial.
logc "driver self-tests (go test)"
if ( cd "$ROOT" && go test . ) >>"$LOG" 2>&1; then
  ok "driver-self-tests (Go driver unit + conformance tests pass)"
else bad "driver-self-tests" "go test failed (see $LOG)"; fi

# ── goldens: <name> <trial-dir> <race?> ─────────────────────────────────────
# race=race → run under the Go race detector (concurrent program); race=plain → go test.
# Every golden: go vet + go build (if a main package) + go test must pass.
GOLDENS=(
  "kv-green           kv            plain"
  "kv-evolution       kv-evolution  plain"
  "kv-xmodel          kv-xmodel     plain"
  "multi              multi         race"
  "noteapi            noteapi       race"
  "counter-ab         counter-ab    race"
  "tdo                tdo           plain"
  "httpd              httpd         race"
  "mcpcalc            mcpcalc       plain"
  "kv-extracted       kv-extracted  plain"
  "tdo-evolve         tdo-evolve    plain"
)

run_golden() { # <name> <dir> <race?>
  local name="$1" dir="$2" race="$3" d="$ROOT/trials/$2"
  logc "golden $name ($dir, $race)"
  if [ ! -d "$d" ]; then bad "$name" "trials/$dir missing (manifest lists it)"; return; fi
  local testcmd=(go test ./e2e/...)
  [ "$race" = "race" ] && testcmd=(go test -race ./e2e/...)
  # If a main package exists it MUST build; a no-main golden skips the build (fine).
  # (An earlier `|| true` here swallowed a real main-package build failure.)
  ( cd "$d" && go vet ./e2e/... && { [ ! -f main.go ] || go build -o /tmp/rg-bin .; } \
      && "${testcmd[@]}" ) >>"$LOG" 2>&1
  local rc=$?
  rm -f /tmp/rg-bin
  if [ $rc -eq 0 ]; then ok "$name (golden: vet+build+test pass${race:+, $race})"
  else bad "$name" "vet/build/test did not all pass (see $LOG)"; fi
}

for spec in "${GOLDENS[@]}"; do run_golden $spec; done

# ── at-scale golden: sgx (~97 intents; non-standard layout — the module lives
# under src/, the frozen e2e under src/e2e). The largest trial, now green under
# the hardened gates: the defect valve fixed its frozen-test compile defect, then
# the BUILD stage implemented the full command surface (it had been a notWiredErr
# stub that only compiled — the real reason it never went green, not context scale).
logc "at-scale golden: sgx"
if [ -d "$ROOT/trials/sgx/src" ]; then
  ( cd "$ROOT/trials/sgx/src" && go vet ./e2e/... && go test ./e2e/... ) >>"$LOG" 2>&1
  if [ $? -eq 0 ]; then ok "sgx-atscale (~97-intent surface green under the hardened gates)"
  else bad "sgx-atscale" "vet/test failed (see $LOG)"; fi
else bad "sgx-atscale" "trials/sgx/src missing"; fi

# counter-ab's Opus-authored oracle (the two-LLM split proof) is frozen by
# regression/oracles.sha1 (sha256), verified in the oracle-manifest block below —
# no separate inline sha1 pin needed.

# ── xmodel cells: a different model family's clean-room impl passes the frozen
# oracle (the portability guard). noteapi-haiku is deliberately excluded — a
# documented startup TOCTOU flakes under contention; a flaky golden poisons it.
XMODEL=(
  "Haiku/kv         kv-haiku        plain"
  "Sonnet/multi     multi-sonnet    plain"
  "Haiku/multi      multi-haiku     plain"
  "Sonnet/noteapi   noteapi-sonnet  plain"
  "Haiku/tdo        tdo-haiku       plain"
  "Haiku/httpd      httpd-haiku     race"
)
run_xmodel() { # <label> <dir> <race?>
  local label="$1" dir="$2" race="$3" d="$ROOT/trials/$2"
  logc "xmodel $label ($dir, $race)"
  if [ ! -d "$d" ]; then bad "xmodel:$label" "trials/$dir missing (manifest lists it)"; return; fi
  # httpd-haiku is httpd's concurrent clean-room twin — it must clear -race too.
  local testcmd=(go test ./e2e/...)
  [ "$race" = "race" ] && testcmd=(go test -race ./e2e/...)
  ( cd "$d" && go vet ./e2e/... && "${testcmd[@]}" ) >>"$LOG" 2>&1
  if [ $? -eq 0 ]; then ok "xmodel:$label (clean-room impl passes the frozen oracle${race:+, $race})"
  else bad "xmodel:$label" "clean-room impl fails the frozen oracle"; fi
}
for cell in "${XMODEL[@]}"; do run_xmodel $cell; done

# ── cross-PROVIDER cells: a different model PROVIDER (OpenAI gpt-5.5 / gpt-5.4 via
# codex-cli) implements clean-room from the build bundle (spec + invariants + domain
# rules; NO tests) and must pass the byte-identical frozen Opus oracle. Closes the
# long-standing "all cross-model evidence is one provider family" caveat. Clean-room
# verified — no oracle/repo refs in any impl (method + audit: trials/XMODEL-MATRIX.md).
XPROV=(
  "GPT-5.5/kv    kv-gpt-5.5    plain"
  "GPT-5.4/kv    kv-gpt-5.4    plain"
  "GPT-5.5/tdo   tdo-gpt-5.5   plain"
  "GPT-5.4/tdo   tdo-gpt-5.4   plain"
)
run_xprov() { # <label> <dir> <race?>
  local label="$1" dir="$2" d="$ROOT/trials/$2"
  logc "xprov $label ($dir)"
  if [ ! -d "$d" ]; then bad "xprov:$label" "trials/$dir missing (manifest lists it)"; return; fi
  ( cd "$d" && go vet ./e2e/... && go test ./e2e/... ) >>"$LOG" 2>&1
  if [ $? -eq 0 ]; then ok "xprov:$label (OpenAI clean-room impl passes the frozen Opus oracle)"
  else bad "xprov:$label" "cross-provider clean-room impl fails the frozen oracle"; fi
}
for cell in "${XPROV[@]}"; do run_xprov $cell; done

# ── polyglot goldens: non-Go trials proving the stack-aware driver generalizes.
# Each runs through the SAME language-agnostic gate the product uses — `intentpkg
# check` (stack-aware completeness + freeze pins) then `intentpkg build` (re-runs
# the ledger's own compile + behavioral [+ race] gates). The driver, not this
# script, knows how each language compiles/tests. Guarded by toolchain presence:
# a missing toolchain is a VISIBLE skip (never a silent pass), so a Go-only
# checkout still gets a green Go suite. <name> <dir> <tool-binary>
POLYGLOT=(
  "rust:rustcli   rustcli   cargo"
  "rust:rustsvc   rustsvc   cargo"
  "python:pycli   pycli     python3"
  "ruby:rubycli   rubycli   ruby"
)
run_polyglot() { # <label> <dir> <tool>
  local label="$1" dir="$2" tool="$3" d="$ROOT/trials/$2"
  logc "polyglot $label ($dir, via intentpkg build)"
  if [ ! -d "$d" ]; then bad "polyglot:$label" "trials/$dir missing (manifest lists it)"; return; fi
  if ! command -v "$tool" >/dev/null 2>&1; then skp "polyglot:$label" "$tool not installed"; return; fi
  ( "$IPKG" check "$d" && "$IPKG" build "$d" ) >>"$LOG" 2>&1
  if [ $? -eq 0 ]; then ok "polyglot:$label (check + build green via the stack-aware driver)"
  else bad "polyglot:$label" "intentpkg check/build did not pass (see $LOG)"; fi
}
for cell in "${POLYGLOT[@]}"; do run_polyglot $cell; done

# ── cross-PROVIDER polyglot cells: OpenAI gpt-5.5 (codex-cli) clean-room-implements
# each non-Go contract from the build bundle (spec + invariants + domain + stack
# adapter; NO tests) and must pass the BYTE-IDENTICAL frozen oracle the Anthropic
# author froze. Extends the Go XPROV cells to Rust/Python/Ruby. Run via the
# language gate directly (these are impl+oracle cells, not full ledgers). Toolchain-
# guarded (visible SKIP). Clean-room audit (oracle-canary) lives in XPROV-AUDIT.md.
run_pxprov() { # <label> <dir> <tool> <test-cmd>
  local label="$1" dir="$2" tool="$3" cmd="$4" d="$ROOT/trials/$2"
  logc "polyglot-xprov $label ($dir)"
  if [ ! -d "$d" ]; then bad "pxprov:$label" "trials/$dir missing (manifest lists it)"; return; fi
  if ! command -v "$tool" >/dev/null 2>&1; then skp "pxprov:$label" "$tool not installed"; return; fi
  ( cd "$d" && sh -c "$cmd" ) >>"$LOG" 2>&1
  if [ $? -eq 0 ]; then ok "pxprov:$label (OpenAI gpt-5.5 clean-room impl passes the frozen oracle)"
  else bad "pxprov:$label" "cross-provider clean-room impl fails the frozen oracle (see $LOG)"; fi
}
run_pxprov "rust:rkv@gpt-5.5"   rustcli-gpt-5.5  cargo   "cargo test --quiet"
run_pxprov "rust:rkvd@gpt-5.5"  rustsvc-gpt-5.5  cargo   "cargo test --quiet"
run_pxprov "python:pykv@gpt-5.5" pycli-gpt-5.5   python3 "python3 -m unittest discover -s tests -p '*_test.py'"
run_pxprov "ruby:rbkv@gpt-5.5"  rubycli-gpt-5.5  ruby    "ruby -Itests tests/rbkv_test.rb"

# ── oracle manifest: every frozen test file matches its recorded sha256.
# A quiet edit to any oracle fails here (the same check `intentpkg verify` runs).
logc "oracle manifest"
MAN="$ROOT/regression/oracles.sha1"
if [ -f "$MAN" ]; then
  bad_pins=0; n_pins=0
  while read -r h p; do
    case "$h" in ''|\#*) continue;; esac
    n_pins=$((n_pins+1))
    if [ ! -f "$ROOT/$p" ]; then echo "missing oracle: $p" >>"$LOG"; bad_pins=$((bad_pins+1))
    else
      a=$(sha256sum "$ROOT/$p" | awk '{print $1}')
      [ "$a" != "$h" ] && { echo "hash mismatch: $p" >>"$LOG"; bad_pins=$((bad_pins+1)); }
    fi
  done < "$MAN"
  if [ $bad_pins -eq 0 ]; then ok "oracles-manifest ($n_pins frozen files pinned)"
  else bad "oracles-manifest" "$bad_pins pin(s) missing/mismatched (see $LOG)"; fi
else
  bad "oracles-manifest" "regression/oracles.sha1 missing"
fi

# ── bundle guard: the bundler is deterministic AND faithful, and review-role
# redaction holds. Replaces the old committed examples/kv-bundle snapshot.
logc "bundle guard"
if [ -x "$IPKG" ] && [ -f "$ROOT/trials/kv/spec.md" ]; then
  rm -rf /tmp/bg-a /tmp/bg-b /tmp/bg-rev
  run "$IPKG" bundle "$ROOT/trials/kv/spec.md" --role build --out /tmp/bg-a
  run "$IPKG" bundle "$ROOT/trials/kv/spec.md" --role build --out /tmp/bg-b
  det=ok
  diff -r /tmp/bg-a /tmp/bg-b >>"$LOG" 2>&1 || det=bad
  # faithfulness: every bundled corpus/skill file equals its source (extraction-stripped ones excepted)
  faith=ok
  for f in skills/INVARIANTS.md domains/common.md domains/operators.md; do
    cmp -s "/tmp/bg-a/$f" "$ROOT/$f" || { echo "unfaithful bundle file: $f" >>"$LOG"; faith=bad; }
  done
  if [ "$det" = ok ] && [ "$faith" = ok ]; then ok "bundle-determinism (byte-identical + faithful)"
  else bad "bundle-determinism" "non-deterministic or unfaithful bundle (see $LOG)"; fi

  run "$IPKG" bundle "$ROOT/trials/kv/spec.md" --role review --out /tmp/bg-rev
  # the reviewer must not receive author-context guidance or the domain file
  leak=0
  grep -q 'enter-to-accept\|harden the spec, never the oracle\|the ambiguity canary' /tmp/bg-rev/skills/test.md && leak=1
  [ -f /tmp/bg-rev/domains/cli-tool.md ] && leak=1
  grep -q '## review context' /tmp/bg-rev/skills/test.md || leak=1
  if [ $leak -eq 0 ]; then ok "review-redaction (no author guidance or domain file reaches the reviewer)"
  else bad "review-redaction" "author-context guidance or domain file leaked into the review bundle"; fi
  rm -rf /tmp/bg-a /tmp/bg-b /tmp/bg-rev
else
  bad "bundle-guard" "intentpkg binary or trials/kv/spec.md missing"
fi

# ── negative fixtures: every gate must demonstrably REJECT its known escape.
# Every new real-world escape becomes a fixture here.
CASES="$ROOT/regression/cases"

# (a) non-compiling frozen suite — the sgx escape. The compile gate MUST reject it.
logc "negative: test-review-rejects-broken (compile gate)"
B="$CASES/test-review-rejects-broken"
if [ -d "$B" ]; then
  ( cd "$B" && go vet ./e2e/... ) >>"$LOG" 2>&1
  if [ $? -ne 0 ]; then ok "neg:compile-gate (go vet rejects the non-compiling suite)"
  else bad "neg:compile-gate" "go vet PASSED a suite that must not compile — fixture rotted or gate weakened"; fi
else bad "neg:compile-gate" "$B missing"; fi

# (b) racy harness — passes plain go test, MUST fail under -race. The
# concurrent-code analogue of the sgx escape; proves the race gate is real.
logc "negative: racy-harness (race gate)"
R="$CASES/racy-harness"
if [ -d "$R" ]; then
  ( cd "$R" && go test ./e2e/... ) >>"$LOG" 2>&1; plain=$?
  ( cd "$R" && go test -race ./e2e/... ) >>"$LOG" 2>&1; raced=$?
  if [ $plain -eq 0 ] && [ $raced -ne 0 ]; then ok "neg:race-gate (-race rejects the racy harness that plain test passes)"
  else bad "neg:race-gate" "plain=$plain race=$raced — want plain pass + race fail (gate blind or fixture rotted)"; fi
else bad "neg:race-gate" "$R missing"; fi

# (b2) race-narrated ledger — the HEADLINE fix, end to end through the driver. A
# full new-format ledger whose review block NARRATES a clean race gate
# (race_gate.exit_status: 0 with pasted "ok" output) while its frozen e2e suite
# contains a REAL data race (passes plain `go test`, fails `go test -race`).
# `intentpkg build` never trusts the narrated race_gate — a triggered race gate
# is ALWAYS re-executed LIVE — so the build must REFUSE and NAME the race gate.
# Run with --skip-check (no freeze manifest_sha256/spec_sha256 needed; the review
# gate + live gate re-execution still run). racy-harness above proves `-race`
# itself catches the race; this proves the DRIVER re-runs it and rejects the lie.
logc "negative: race-narrated (build re-executes -race, refuses a narrated pass)"
RN="$CASES/race-narrated"
if [ -d "$RN" ]; then
  T=$(mktemp -d); cp -r "$RN"/. "$T"/
  rn_out=$("$IPKG" build "$T" --skip-check 2>&1); rn_rc=$?; echo "$rn_out" >>"$LOG"
  rm -rf "$T"
  if [ $rn_rc -ne 0 ] && echo "$rn_out" | grep -q "race gate"; then
    ok "neg:race-narrated (build re-runs -race and refuses the narrated race_gate pass)"
  else bad "neg:race-narrated" "rc=$rn_rc — want non-zero + a 'race gate' refusal (see $LOG)"; fi

  # (b3) race-narrated, IDENTICAL race/test commands — the skip-optimization
  # escape a code reviewer found in this fixture: setting gates.race equal to
  # gates.test (i.e. dropping `-race` entirely) on a Go ledger used to hit the
  # "no separate detector for this stack" skip branch and never re-verify the
  # race gate at all, silently passing a real data race. gates.race must differ
  # from gates.test on a stack with a real detector (Go here); build must now
  # REFUSE and name the mismatch, not silently accept it as already-covered.
  logc "negative: race-narrated, gates.race == gates.test (Go stack skip-escape)"
  if [ -d "$RN" ]; then
    T=$(mktemp -d); cp -r "$RN"/. "$T"/
    sed -i.bak 's/race: "go test -race \.\/e2e\/\.\.\."/race: "go test .\/e2e\/..."/' "$T/tests/intent-map.yaml"
    rm -f "$T/tests/intent-map.yaml.bak"
    ridc_out=$("$IPKG" build "$T" --skip-check 2>&1); ridc_rc=$?; echo "$ridc_out" >>"$LOG"
    rm -rf "$T"
    if [ $ridc_rc -ne 0 ] && echo "$ridc_out" | grep -q "identical to gates.test"; then
      ok "neg:race-narrated-identical-cmd (Go race gate == test gate is refused, not silently skipped)"
    else bad "neg:race-narrated-identical-cmd" "rc=$ridc_rc — want non-zero + an 'identical to gates.test' refusal (see $LOG)"; fi
  else bad "neg:race-narrated-identical-cmd" "$RN missing"; fi
else bad "neg:race-narrated" "$RN missing"; fi

# (c) new-format ledger — exercises intentpkg check's single-ledger schema path
# (the legacy trials don't). The committed fixture must pass; a spec-tampered
# copy must fail the ratchet gate.
logc "new-format ledger check"
NF="$CASES/ledger-newformat"
if [ -d "$NF" ]; then
  ( "$IPKG" check "$NF" ) >>"$LOG" 2>&1; nf_ok=$?
  T=$(mktemp -d); cp -r "$NF"/. "$T"/; echo "# drift" >> "$T/spec.md"
  nf_out=$("$IPKG" check "$T" 2>&1); nf_tamper=$?; echo "$nf_out" >>"$LOG"
  rm -rf "$T"
  # the fail must be the ratchet's change_event message, not an incidental parse error.
  if [ $nf_ok -eq 0 ] && [ $nf_tamper -ne 0 ] && echo "$nf_out" | grep -q "change_event"; then
    ok "newformat-ledger (check passes; spec-tamper trips the ratchet gate)"
  else bad "newformat-ledger" "check=$nf_ok tamper=$nf_tamper — want pass + ratchet 'change_event' fail (see $LOG)"; fi
else bad "newformat-ledger" "$NF missing"; fi

# (c2) evolved ledger — the ratchet's exact-hash ALLOW branch: a spec drifted from
# its recorded hash but WITH a change_event that AUTHORIZES the new hash must PASS;
# removing that authorizing hash (a bare change_event) must FAIL — one change_event
# cannot license arbitrary drift.
logc "evolved ledger check (ratchet exact-hash allow branch)"
EV="$CASES/ledger-evolved"
if [ -d "$EV" ]; then
  ( "$IPKG" check "$EV" ) >>"$LOG" 2>&1; ev_ok=$?
  T=$(mktemp -d); cp -r "$EV"/. "$T"/
  grep -v 'spec_sha256: 319bdff9644a' "$T/tests/intent-map.yaml" > "$T/tests/.x" && mv "$T/tests/.x" "$T/tests/intent-map.yaml"
  ev_out=$("$IPKG" check "$T" 2>&1); ev_unauth=$?; echo "$ev_out" >>"$LOG"
  rm -rf "$T"
  # the fail must be the ratchet refusing unauthorized drift, not an incidental parse error.
  if [ $ev_ok -eq 0 ] && [ $ev_unauth -ne 0 ] && echo "$ev_out" | grep -q "authorizes the new hash"; then
    ok "evolved-ledger (authorized drift passes; unauthorized drift — bare change_event — fails)"
  else bad "evolved-ledger" "ok=$ev_ok unauth=$ev_unauth — want pass + unauthorized-drift 'authorizes the new hash' fail (see $LOG)"; fi
else bad "evolved-ledger" "$EV missing"; fi

# (c3) httpd race-gate evidence — a TRIGGERED race gate must carry executed evidence
# (command/exit/output), not just triggered_by. check passes on the real ledger;
# stripping the evidence back to triggered_by must FAIL (the artifact-completeness gate).
logc "httpd race-gate evidence (check completeness)"
if [ -d "$ROOT/trials/httpd" ]; then
  ( "$IPKG" check "$ROOT/trials/httpd" ) >>"$LOG" 2>&1; hp_ok=$?
  T=$(mktemp -d); cp -r "$ROOT/trials/httpd"/. "$T"/
  # strip the executed race-gate evidence (command..note) back to just triggered_by
  awk '
    drop==1 { if ($0 ~ /^      note:/) drop=0; next }
    /^      triggered_by:/ { print; armed=1; next }
    armed==1 && /^      command:/ { drop=1; armed=0; next }
    armed==1 { armed=0; print; next }
    { print }
  ' "$T/tests/intent-map.yaml" > "$T/tests/.x" && mv "$T/tests/.x" "$T/tests/intent-map.yaml"
  hp_out=$("$IPKG" check "$T" 2>&1); hp_strip=$?; echo "$hp_out" >>"$LOG"
  rm -rf "$T"
  # the fail must be the race-gate completeness message, not an incidental parse error.
  if [ $hp_ok -eq 0 ] && [ $hp_strip -ne 0 ] && echo "$hp_out" | grep -q "race gate is triggered"; then
    ok "httpd-racegate-evidence (check passes; stripped race-gate evidence fails)"
  else bad "httpd-racegate-evidence" "ok=$hp_ok strip=$hp_strip — want pass + 'race gate is triggered' fail (see $LOG)"; fi
else bad "httpd-racegate-evidence" "trials/httpd missing"; fi

# (d) tdo driver gates — the first real new-format trial: check + the
# re-executing build gate must pass on a genuine ready ledger; tampering the
# frozen oracle must trip both. Exercises the live build-gate re-execution in CI.
logc "tdo driver gates (real new-format trial)"
if [ -d "$ROOT/trials/tdo" ]; then
  ( "$IPKG" check "$ROOT/trials/tdo" ) >>"$LOG" 2>&1; tdo_chk=$?
  ( "$IPKG" build "$ROOT/trials/tdo" ) >>"$LOG" 2>&1; tdo_bld=$?
  T=$(mktemp -d); cp -r "$ROOT/trials/tdo"/. "$T"/; echo "// tamper" >> "$T/e2e/tdo_test.go"
  tdo_out=$("$IPKG" build "$T" 2>&1); tdo_tamper=$?; echo "$tdo_out" >>"$LOG"
  rm -rf "$T"
  # the refusal must be the frozen-oracle pin mismatch, not an incidental parse error.
  if [ $tdo_chk -eq 0 ] && [ $tdo_bld -eq 0 ] && [ $tdo_tamper -ne 0 ] && echo "$tdo_out" | grep -q "pin mismatch"; then
    ok "tdo-driver-gates (check + build pass; oracle-tamper refuses the build)"
  else bad "tdo-driver-gates" "check=$tdo_chk build=$tdo_bld tamper=$tdo_tamper — want oracle 'pin mismatch' refusal (see $LOG)"; fi
else bad "tdo-driver-gates" "trials/tdo missing"; fi

# (e) extraction trial — the EXTRACTION path (existing code -> spec). check
# (with the provenance:extracted fidelity gate) + build must pass; emptying the
# fidelity evidence must fail check. Exercises the fidelity round-trip gate in CI.
logc "kv-extracted fidelity gate (extraction path)"
if [ -d "$ROOT/trials/kv-extracted" ]; then
  ( "$IPKG" check "$ROOT/trials/kv-extracted" ) >>"$LOG" 2>&1; kx_chk=$?
  ( "$IPKG" build "$ROOT/trials/kv-extracted" ) >>"$LOG" 2>&1; kx_bld=$?
  T=$(mktemp -d); cp -r "$ROOT/trials/kv-extracted"/. "$T"/
  # empty the first fidelity evidence block (`  evidence: |` + its indented lines)
  awk '
    done==0 && /^  evidence: \|[[:space:]]*$/ { print "  evidence: \"\""; skip=1; done=1; next }
    skip==1 && /^    / { next }
    skip==1 { skip=0 }
    { print }
  ' "$T/tests/intent-map.yaml" > "$T/tests/.x" && mv "$T/tests/.x" "$T/tests/intent-map.yaml"
  kx_out=$("$IPKG" check "$T" 2>&1); kx_tamper=$?; echo "$kx_out" >>"$LOG"
  rm -rf "$T"
  # the fail must be the emptied-fidelity-evidence message, not an incidental parse error.
  if [ $kx_chk -eq 0 ] && [ $kx_bld -eq 0 ] && [ $kx_tamper -ne 0 ] && echo "$kx_out" | grep -q "fidelity.evidence is empty"; then
    ok "kv-extracted-fidelity (check+build pass; emptied fidelity evidence fails check)"
  else bad "kv-extracted-fidelity" "chk=$kx_chk build=$kx_bld tamper=$kx_tamper — want 'fidelity.evidence is empty' fail (see $LOG)"; fi
else bad "kv-extracted-fidelity" "trials/kv-extracted missing"; fi

# (f) mutation drill — the test-quality escalation (catches weak-but-non-vacuous
# tests the stub baseline cannot). tdo is the strong reference suite: every
# sampled mutant must be killed (kill score 1.00). A weakened tdo suite is caught.
logc "mutation drill (tdo reference suite)"
if [ -d "$ROOT/trials/tdo" ]; then
  # drill on a TEMP COPY, never the committed trial: a SIGKILL mid-drill could
  # otherwise leave a mutant in the repo (belt-and-suspenders over the fileGuard).
  T=$(mktemp -d); cp -r "$ROOT/trials/tdo"/. "$T"/
  dout=$("$IPKG" drill "$T" 2>&1); drc=$?
  rm -rf "$T"
  echo "$dout" >>"$LOG"
  if [ $drc -eq 0 ] && echo "$dout" | grep -q "kill score 1.00"; then
    ok "mutation-drill (tdo reference suite kills every sampled mutant)"
  else bad "mutation-drill" "drill rc=$drc or kill score < 1.00 (see $LOG)"; fi
else bad "mutation-drill" "trials/tdo missing"; fi

# (g) defect valve — the freeze's one priced release valve (intentpkg repair):
# admit a scaffolding-only fix to a frozen test with a real toolchain defect
# (compile passes after), REFUSE one that touches an assertion line.
logc "defect valve (intentpkg repair)"
DV="$CASES/defect-valve"
if [ -d "$DV" ]; then
  T=$(mktemp -d); cp -r "$DV"/. "$T"/
  ( "$IPKG" repair "$T" --frozen e2e/dv_test.go --proposed "$T/proposed/scaffold.txt" \
      --compile "go vet ./e2e/..." --from "$T" ) >>"$LOG" 2>&1; dv_admit=$?
  T2=$(mktemp -d); cp -r "$DV"/. "$T2"/
  ( "$IPKG" repair "$T2" --frozen e2e/dv_test.go --proposed "$T2/proposed/assertion.txt" \
      --compile "go vet ./e2e/..." --from "$T2" ) >>"$LOG" 2>&1; dv_refuse=$?
  rm -rf "$T" "$T2"
  if [ $dv_admit -eq 0 ] && [ $dv_refuse -ne 0 ]; then
    ok "defect-valve (admits scaffolding-only repair; refuses an assertion change)"
  else bad "defect-valve" "admit=$dv_admit refuse=$dv_refuse — want admit=0 refuse!=0 (see $LOG)"; fi
else bad "defect-valve" "$DV missing"; fi

# (g2) defect valve — assertion SWAP. A multiset-balanced swap of two distinct
# assertion lines is still an assertion change; the valve must REFUSE it. Guards
# against a position-blind assertion check (a real escape: a line-multiset diff
# admits this swap that the positional diff correctly refuses).
logc "defect valve: assertion swap"
SW="$CASES/repair-swap"
if [ -d "$SW" ]; then
  T=$(mktemp -d); cp -r "$SW"/. "$T"/
  ( "$IPKG" repair "$T" --frozen e2e/dv_test.go --proposed "$T/proposed/swap.txt" \
      --compile "go vet ./e2e/..." --from "$T" ) >>"$LOG" 2>&1; sw_refuse=$?
  rm -rf "$T"
  if [ $sw_refuse -ne 0 ]; then ok "defect-valve-swap (refuses a multiset-balanced assertion swap)"
  else bad "defect-valve-swap" "repair ADMITTED an assertion swap (exit 0) — the gate is position-blind"; fi
else bad "defect-valve-swap" "$SW missing"; fi

# (h) vacuous-test — a test that PASSES against a deliberately empty stub (the
# stub-baseline escape). Under -tags stub the vacuous test must still pass while a
# strengthened test must fail; both pass against the real impl (suite satisfiable).
# Mechanizes the stub-baseline signal (skills/test.md) the way racy-harness does -race.
logc "negative: vacuous-test (stub baseline)"
V="$CASES/vacuous-test"
if [ -d "$V" ]; then
  ( cd "$V" && go test -tags stub -run Test_vacuous ./e2e/... ) >>"$LOG" 2>&1; vac_stub=$?
  ( cd "$V" && go test -tags stub -run Test_real    ./e2e/... ) >>"$LOG" 2>&1; real_stub=$?
  ( cd "$V" && go test ./e2e/... ) >>"$LOG" 2>&1; real_impl=$?
  if [ $vac_stub -eq 0 ] && [ $real_stub -ne 0 ] && [ $real_impl -eq 0 ]; then
    ok "neg:vacuous-test (vacuous test survives the empty stub; a real assertion is killed by it)"
  else bad "neg:vacuous-test" "vac_stub=$vac_stub real_stub=$real_stub real_impl=$real_impl — want vac=0, real_stub!=0, real_impl=0 (see $LOG)"; fi
else bad "neg:vacuous-test" "$V missing"; fi

say ""
skipmsg=""
[ $skip -ne 0 ] && skipmsg=", $skip skipped (${skip_names[*]})"
say "== $pass passed, $fail failed$skipmsg =="
if [ $fail -ne 0 ]; then
  say "failed: ${fail_names[*]}"
  say "--- last-run.log (tail) ---"
  tail -40 "$LOG"
  exit 1
fi
exit 0
