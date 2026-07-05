package main

// The gate verbs: build, fidelity, drill, repair, evolve, the thin stage
// helpers (describe/test), and verify. These EXECUTE gate commands taken
// verbatim from the target repo's ledger via the shell, in that repo's
// directory — the same posture as running make / go test / CI on a repo. The
// driver enforces gate ordering and anti-fabrication; it does not sandbox the
// commands it re-executes. Faithful ports of intentpkg.py's cmd_* functions.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

// fileGuard snapshots files before an in-place mutation (drill/repair) and
// restores them on a panic or a SIGINT/SIGTERM, so an interrupted run never
// leaves a stranger's source or a frozen oracle mutated on disk. The happy path
// restores explicitly; this is the safety net for the interrupt window.
type fileGuard struct {
	orig map[string][]byte // path -> bytes at snapshot time (nil = file did not exist)
}

func newFileGuard(paths ...string) *fileGuard {
	g := &fileGuard{orig: map[string][]byte{}}
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			g.orig[p] = b
		} else {
			g.orig[p] = nil
		}
	}
	return g
}

func (g *fileGuard) restore() {
	for p, b := range g.orig {
		if b == nil {
			os.Remove(p)
		} else {
			os.WriteFile(p, b, 0o644)
		}
	}
}

// arm traps SIGINT/SIGTERM: on receipt it restores the snapshot and exits 130.
// The returned func stops the trap; call it once the mutation window is over.
func (g *fileGuard) arm() func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case <-ch:
			g.restore()
			fmt.Fprintln(os.Stderr, "\nintentpkg: interrupted — restored mutated file(s) to their pre-run bytes")
			os.Exit(130)
		case <-done:
		}
	}()
	return func() { signal.Stop(ch); close(done) }
}

// runShell runs `cmd` via `sh -c` in dir, capturing stdout+stderr combined.
// timeoutSec == 0 means no timeout. Returns (exitCode, output, execErr); execErr
// is non-nil only when the command could not be run or timed out.
func runShell(cmd, dir string, timeoutSec int) (int, string, error) {
	var ctx context.Context
	var cancel context.CancelFunc
	if timeoutSec > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()
	c := exec.CommandContext(ctx, "sh", "-c", cmd)
	c.Dir = dir
	// Put the command in its own process group and, on ctx cancel/timeout, SIGKILL
	// the WHOLE group (not just `sh`), so a timed-out `go test` subtree can't leave
	// orphans holding the output pipe. WaitDelay bounds Wait() so Run() can never
	// block forever on such an orphan even if the group kill races.
	c.SysProcAttr = sysProcAttr()
	c.Cancel = func() error { return killProcGroup(c) }
	c.WaitDelay = 10 * time.Second
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	err := c.Run()
	out := buf.String()
	if ctx.Err() == context.DeadlineExceeded {
		return -1, out, fmt.Errorf("command timed out after %ds", timeoutSec)
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out, nil
		}
		return -1, out, err
	}
	return 0, out, nil
}

func ledgerData(repo string) (string, map[string]any) {
	ledger, err := findLedger(repo)
	if err != nil {
		die(err.Error())
	}
	b, err := os.ReadFile(ledger)
	if err != nil {
		die(err.Error())
	}
	parsed, perr := parseYAML(string(b))
	if perr != nil {
		die(fmt.Sprintf("could not parse %s: %v", ledger, perr))
	}
	data, ok := parsed.(map[string]any)
	if !ok {
		// mirrors callers that .get on a dict; a non-mapping ledger is unusable
		die(fmt.Sprintf("could not parse %s: top level is not a mapping", ledger))
	}
	return ledger, data
}

func moduleRootDir(repo string, data map[string]any) string {
	mrv := "."
	if pyTruthy(data["module_root"]) {
		mrv = toStr(data["module_root"])
	}
	mr := mrv
	if !filepath.IsAbs(mrv) {
		mr = filepath.Join(repo, mrv)
	}
	if fi, e := os.Stat(mr); e == nil && fi.IsDir() {
		return mr
	}
	return repo
}

// oracleFileRe captures the `file:` field of a flow-map oracle pin line
// ("- {file: X, sha256: Y}", any spacing); oracleShaRe captures the `sha256:`
// prefix so only the hex is swapped. Both are line-scoped by updateOraclePin.
var (
	oracleFileRe = regexp.MustCompile(`file:\s*([^,}\s]+)`)
	oracleShaRe  = regexp.MustCompile(`(sha256:\s*)[0-9a-fA-F]+`)
)

// updateOraclePin rewrites, in place, the sha256 of the oracle-pin line whose
// file basename == fileBase to newSha. Only lines carrying BOTH `file:` and
// `sha256:` (a flow-map pin) are touched, so a spec_sha256 / manifest_sha256 /
// new_sha256 line is never disturbed. No matching line -> a silent no-op (a
// fixture with no suite.oracles keeps its exact bytes).
func updateOraclePin(ledger, fileBase, newSha string) error {
	b, err := os.ReadFile(ledger)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	changed := false
	for i, ln := range lines {
		if !strings.Contains(ln, "file:") || !strings.Contains(ln, "sha256:") {
			continue
		}
		fm := oracleFileRe.FindStringSubmatch(ln)
		if fm == nil || filepath.Base(strings.TrimSpace(fm[1])) != fileBase {
			continue
		}
		lines[i] = oracleShaRe.ReplaceAllString(ln, "${1}"+newSha)
		changed = true
	}
	if !changed {
		return nil
	}
	return os.WriteFile(ledger, []byte(strings.Join(lines, "\n")), 0o644)
}

func appendHistoryEntry(ledger, entry string) error {
	b, err := os.ReadFile(ledger)
	if err != nil {
		return err
	}
	raw := string(b)
	trimmed := strings.TrimRight(raw, "\n")
	var out string
	switch {
	case strings.HasSuffix(trimmed, "history: []") || strings.HasSuffix(trimmed, "history: {}"):
		// An inline-empty history block can't take an appended sequence item —
		// promote it to a block header first. (Improves on the Python original,
		// which appended after `history: []` and produced invalid YAML.)
		base := strings.TrimSuffix(strings.TrimSuffix(trimmed, "history: []"), "history: {}")
		out = base + "history:\n" + entry
	case strings.Contains(raw, "\nhistory:") || strings.HasPrefix(raw, "history:"):
		out = trimmed + "\n" + entry
	default:
		out = trimmed + "\n\nhistory:\n" + entry
	}
	return os.WriteFile(ledger, []byte(out), 0o644)
}

// ── fidelity ────────────────────────────────────────────────────────────────

func cmdFidelity(repoArg string) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	_, data := ledgerData(repo)
	gates := getMap(data, "gates")
	if !pyTruthy(gates["test"]) {
		die("ledger has no gates.test to run the fidelity round-trip with")
	}
	testCmd := toStr(gates["test"])
	mr := moduleRootDir(repo, data)
	fmt.Printf("fidelity round-trip: `%s` (candidate suite vs the code under %s/)\n", testCmd, filepath.Base(mr))
	rc, out, _ := runShell(testCmd, mr, 0)
	fmt.Println(out)
	fmt.Printf("fidelity round-trip exit: %d\n", rc)
	fmt.Fprintln(os.Stderr, "# record the partition in the ledger `fidelity:` block — candidate_total, "+
		"passed, confirmed_gaps (failures that are real code gaps, not extraction "+
		"errors), and paste the output above as `evidence`. A failure is either an "+
		"extraction error (fix the spec) or a confirmed gap (record it).")
	if rc == 0 {
		os.Exit(0)
	}
	os.Exit(1)
}

// ── build (the gate) ─────────────────────────────────────────────────────────

// raceConcurrencyOps is the operator set whose presence in ANY intent's
// operators_used arms the race gate (concurrency semantics that a -race run must
// clear). Shared by check (evidence requirement) and build (live re-verification).
var raceConcurrencyOps = map[string]bool{
	"merges_responses":          true,
	"tolerates_partial_failure": true,
	"times_out_in":              true,
}

// raceTriggered reports whether any intent uses a concurrency operator, i.e. the
// race gate is required for this ledger. It inspects each intent's operators_used
// entries (either a `{op: arg}` mapping or a bare `op` scalar).
func raceTriggered(intents []any) bool {
	for _, itAny := range intents {
		it, ok := itAny.(map[string]any)
		if !ok {
			continue
		}
		ops, _ := it["operators_used"].([]any)
		for _, opAny := range ops {
			key := ""
			if opm, ok := opAny.(map[string]any); ok {
				key = firstKey(opm)
			} else {
				key = toStr(opAny)
			}
			if raceConcurrencyOps[key] {
				return true
			}
		}
	}
	return false
}

// raceStackHasNoDetector reports whether a stack's toolchain has no distinct
// race-detector invocation, so its `gates.race` is legitimately expected to be
// byte-identical to `gates.test` — true for Rust/Python/Ruby (verified against
// every trial of each stack in this repo: rustcli/rustsvc/pycli/rubycli all
// set gates.race == gates.test). Go — and any empty/unrecognized stack, the
// same fallback langConv and assertReFor already use — DOES have one
// (`go test -race`), so it is NOT in this set: every real Go trial's race
// command differs from its test command, and an identical pair is a
// misconfigured (or narration-defeating) ledger, not "no sanitizer available".
func raceStackHasNoDetector(stack string) bool {
	switch strings.ToLower(strings.TrimSpace(stack)) {
	case "rust", "python", "ruby":
		return true
	default: // go, "", unrecognized -> the go convention
		return false
	}
}

func cmdBuild(repoArg string, noReview, skipCheck bool, gateTimeout int) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	ledger, err := findLedger(repo)
	if err != nil {
		die(err.Error())
	}
	b, err := os.ReadFile(ledger)
	if err != nil {
		die(err.Error())
	}
	parsed, perr := parseYAML(string(b))
	if perr != nil {
		die(fmt.Sprintf("could not parse %s: %v", ledger, perr))
	}
	data, _ := parsed.(map[string]any)
	if data == nil {
		data = map[string]any{}
	}

	if skipCheck {
		fmt.Fprintln(os.Stderr, "build: --skip-check set — structural check (ratchet/manifest/"+
			"completeness/fidelity) bypassed")
		_ = appendHistoryEntry(ledger,
			"  - kind: consent\n"+
				"    receipt:\n"+
				"      decision: \"build with --skip-check (structural check bypassed)\"\n"+
				"      options_presented: [\"run intentpkg check\", \"bypass with --skip-check\"]\n"+
				"      chosen: \"bypass with --skip-check\"\n"+
				"      rationale: \"operator override; ratchet/oracle-manifest/completeness not enforced this build\"\n"+
				"      decided_by: operator\n"+
				"      date: null\n")
	} else {
		cmdCheck(repoArg) // exits non-zero on any structural failure
	}

	var missing []string
	addM := func(s string) { missing = append(missing, s) }

	suite := getMap(data, "suite")
	review := getMap(suite, "review")
	intents, _ := data["intents"].([]any)

	if toStr(review["verdict"]) != "ready" {
		addM(fmt.Sprintf("review verdict is %s, need 'ready'", pyReprAny(review["verdict"])))
	}
	cg := getMap(review, "compile_gate")
	if !pyTruthy(cg["command"]) {
		addM("review.compile_gate.command is empty (gate was not run)")
	}
	if outputEvidenceBad(cg["output"]) {
		addM("review.compile_gate.output is empty (no evidence pasted)")
	}
	if pyStr(cg["exit_status"]) != "0" {
		addM(fmt.Sprintf("review.compile_gate.exit_status is %s, need 0", pyReprAny(cg["exit_status"])))
	}
	if len(intents) > 0 {
		if n, ok := pyInt(review["intents_reviewed"]); ok {
			if n != len(intents) {
				addM(fmt.Sprintf("intents_reviewed=%s != intent rows=%d", pyStr(review["intents_reviewed"]), len(intents)))
			}
		} else {
			addM(fmt.Sprintf("intents_reviewed is %s (not an int)", pyReprAny(review["intents_reviewed"])))
		}
	} else {
		addM("no intent rows to verify the review count against")
	}

	cs := getMap(review, "contamination_scan")
	if r, ok := cs["result"]; ok && r != nil && r != "clean" {
		addM(fmt.Sprintf("review contamination_scan.result is %s, not 'clean'", pyReprAny(r)))
	}

	moduleRootTruthy := pyTruthy(data["module_root"])
	gates := getMap(data, "gates")

	// Gate execution timeouts (seconds). Defaults: 300 for the fast compile/static
	// gate, 600 for the behavioral + race gates. --gate-timeout (>0) overrides both.
	compileTimeout, behavioralTimeout := 300, 600
	if gateTimeout > 0 {
		compileTimeout, behavioralTimeout = gateTimeout, gateTimeout
	}

	if len(missing) == 0 && pyTruthy(cg["command"]) && moduleRootTruthy {
		mr := moduleRootDir(repo, data)
		cmd := toStr(cg["command"])
		rc, _, execErr := runShell(cmd, mr, compileTimeout)
		if execErr != nil {
			addM(fmt.Sprintf("could not re-execute compile gate `%s`: %v", cmd, execErr))
		} else if rc != 0 {
			addM(fmt.Sprintf("re-executed compile gate `%s` exited %d "+
				"(recorded %s) — narrated/stale gate", cmd, rc, pyStr(cg["exit_status"])))
		}

		// behavioralRan records that the behavioral (test) gate actually executed
		// LIVE and green in THIS build — the only thing the race gate may lean on to
		// avoid a redundant second run when race and test share a command.
		behavioralRan := false
		if len(missing) == 0 && pyTruthy(gates["test"]) {
			tc := toStr(gates["test"])
			rc, _, execErr := runShell(tc, mr, behavioralTimeout)
			if execErr != nil {
				addM(fmt.Sprintf("could not run behavioral gate `%s`: %v", tc, execErr))
			} else if rc != 0 {
				addM(fmt.Sprintf("behavioral gate `%s` exited %d "+
					"— the frozen suite does not pass on the built implementation", tc, rc))
			} else {
				behavioralRan = true
			}
		}

		// Race gate: when a concurrency operator is present the build NEVER trusts
		// the recorded race_gate.exit_status (check already forces it to 0 for a
		// passing ledger, so trusting it would be pure narration). Instead it
		// independently re-verifies -race LIVE, exactly like the compile/behavioral
		// gates above.
		if raceTriggered(intents) {
			raceCmd := toStr(gates["race"])
			testCmd := toStr(gates["test"])
			switch {
			case raceCmd == "":
				addM("race gate is triggered (concurrency operators present) but " +
					"gates.race is empty (no command to execute)")
			case raceCmd == testCmd && !raceStackHasNoDetector(toStr(data["stack"])):
				// This stack (Go, or an unrecognized/empty stack — the same
				// default every other stack-aware check in this driver falls back
				// to) HAS a distinct race-detector invocation (`-race`). A
				// `gates.race` byte-identical to `gates.test` here is not "no
				// sanitizer available" — every real Go trial's race command differs
				// from its test command — so treating it as already-covered would
				// let a ledger silently disable the live race re-verification this
				// gate exists to provide. Fail closed instead of skipping.
				addM(fmt.Sprintf("race gate is triggered (concurrency operators present) but "+
					"gates.race is identical to gates.test (%s) — this stack has a distinct "+
					"race detector; point gates.race at it (e.g. `go test -race ./...`) instead "+
					"of the plain behavioral command", pyReprAny(testCmd)))
			case raceCmd == testCmd && behavioralRan:
				// A stack with no separate detector invocation (Rust/Python/Ruby,
				// verified against every trial of each in this repo): the behavioral
				// command already ran LIVE and green this build. No narration is
				// trusted here — nothing below came from the ledger's recorded
				// exit_status — so there is nothing left to re-verify.
			default:
				rc, out, execErr := runShell(raceCmd, mr, behavioralTimeout)
				if execErr != nil || rc != 0 {
					tail := out
					if len(tail) > 600 {
						tail = tail[len(tail)-600:]
					}
					reason := fmt.Sprintf("exited %d", rc)
					if execErr != nil {
						reason = fmt.Sprintf("exited (%v)", execErr)
					}
					addM(fmt.Sprintf("re-executed race gate `%s` %s "+
						"(concurrency operators present; -race must pass)\n%s", raceCmd, reason, tail))
				}
			}
		}
	}

	// freeze-pin verification: the reviewed copy must equal the frozen copy
	if len(missing) == 0 {
		var tree string
		if moduleRootTruthy {
			mr := moduleRootDir(repo, data)
			treeRel := "e2e"
			if pyTruthy(suite["tree"]) {
				treeRel = toStr(suite["tree"])
			}
			tree = filepath.Join(mr, treeRel)
		}
		oracles, _ := suite["oracles"].([]any)
		for _, oAny := range oracles {
			o, ok := oAny.(map[string]any)
			if !ok {
				continue
			}
			of := toStr(o["file"])
			oh := toStr(o["sha256"])
			if tree != "" && of != "" {
				fp := filepath.Join(tree, of)
				if fi, e := os.Stat(fp); e == nil && !fi.IsDir() {
					if h, _ := sha256File(fp); h != oh {
						addM(fmt.Sprintf("frozen-test pin mismatch: %s (reviewed copy != run copy)", of))
					}
				} else {
					addM(fmt.Sprintf("frozen oracle missing: %s", of))
				}
			} else if of != "" {
				addM(fmt.Sprintf("frozen oracle missing: %s", of))
			}
		}
	}

	if len(missing) > 0 && !noReview {
		fmt.Fprintln(os.Stderr, "build REFUSED — the review gate is not satisfied:")
		for _, m := range missing {
			fmt.Fprintf(os.Stderr, "  ✗ %s\n", m)
		}
		fmt.Fprintln(os.Stderr, "\nfix: run the TEST stage's review context to a `ready` verdict with an "+
			"executed compile gate, or pass --no-review to record an explicit, audited "+
			"exception (never a silent skip).")
		os.Exit(1)
	}

	if len(missing) > 0 && noReview {
		entry := "  - kind: consent\n" +
			"    receipt:\n" +
			"      decision: \"build with --no-review (review gate bypassed)\"\n" +
			"      options_presented: [\"run the review gate\", \"bypass with --no-review\"]\n" +
			"      chosen: \"bypass with --no-review\"\n" +
			fmt.Sprintf("      rationale: \"operator override; unmet: %s\"\n", strings.Join(missing, "; ")) +
			"      decided_by: operator\n" +
			"      date: null\n"
		_ = appendHistoryEntry(ledger, entry)
		fmt.Fprintf(os.Stderr, "build proceeding under --no-review; consent entry appended to %s history\n", ledger)
	}

	suffix := ""
	if len(missing) > 0 && noReview {
		suffix = " (via recorded --no-review exception)"
	}
	fmt.Printf("build gate PASSED for %s%s\n", filepath.Base(repo), suffix)
	name := filepath.Base(repo)
	fmt.Println("next: run the build skill in a builder context (a build-role bundle):")
	fmt.Printf("  intentpkg bundle %s/spec.md --role build --out /tmp/%s-build --target %s\n", name, name, name)
	fmt.Println("  # then point the builder agent at the bundle; it implements to green against the frozen tests.")
}

// ── drill (mutation) ─────────────────────────────────────────────────────────

// isTestFileName reports whether base looks like a test file for the stack's
// convention (so the mutation drill never mutates the oracle itself): every stack
// uses <name>_test<ext> (Go: *_test.go), and the snake_case stacks additionally
// use test_<name><ext>.
func isTestFileName(base string, conv testConv) bool {
	if strings.HasSuffix(base, "_test"+conv.ext) {
		return true
	}
	if conv.ext != ".go" && strings.HasPrefix(base, "test_") && strings.HasSuffix(base, conv.ext) {
		return true
	}
	return false
}

func cmdDrill(repoArg string) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	_, data := ledgerData(repo)
	gates := getMap(data, "gates")
	if !pyTruthy(gates["test"]) {
		die("ledger has no gates.test for the mutation drill")
	}
	testCmd := toStr(gates["test"])
	mr := moduleRootDir(repo, data)

	// Source discovery is stack-aware: the mutation swaps (==/!=, <=/<, &&/|| …) are
	// valid across Go/Rust/Python/Ruby, so we mutate the stack's source extension
	// (from the ledger's top-level `stack:`), not a hardcoded *.go. Files under the
	// frozen suite tree and test-named files are excluded — they are the oracle,
	// not the implementation under test.
	conv := langConv(toStr(data["stack"]))
	suite := getMap(data, "suite")
	treeRel := "e2e"
	if pyTruthy(suite["tree"]) {
		treeRel = toStr(suite["tree"])
	}
	tree := filepath.Join(mr, treeRel)

	var srcs []string
	filepath.WalkDir(mr, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != mr {
				base := filepath.Base(p)
				if p == tree || strings.HasPrefix(base, ".") ||
					base == "target" || base == "node_modules" || base == "__pycache__" {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(p, conv.ext) || isTestFileName(filepath.Base(p), conv) {
			return nil
		}
		srcs = append(srcs, p)
		return nil
	})
	sort.Strings(srcs)
	if len(srcs) == 0 {
		die(fmt.Sprintf("no implementation source (*%s) to mutate under %s", conv.ext, mr))
	}

	drillCmd := testCmd
	if strings.Contains(testCmd, "go test") {
		drillCmd = strings.Replace(testCmd, "go test", "go test -count=1", 1)
	}
	rc, _, _ := runShell(drillCmd, mr, 600)
	if rc != 0 {
		die("suite is not green at baseline — the mutation drill needs a passing suite")
	}

	// An interrupted drill must not leave a mutant on disk. The per-iteration
	// restore handles the happy path; the guard covers panic / SIGINT / SIGTERM.
	guard := newFileGuard(srcs...)
	disarm := guard.arm()
	defer disarm()
	defer guard.restore()

	swaps := [][2]string{
		{" == ", " != "}, {" != ", " == "}, {" < ", " <= "}, {" > ", " >= "},
		{" <= ", " < "}, {" >= ", " > "}, {" && ", " || "}, {" || ", " && "},
	}
	type site struct {
		file     string
		idx      int
		old, new string
	}
	var sites []site
	for _, f := range srcs {
		b, _ := os.ReadFile(f)
		for i, line := range pySplitlines(string(b)) {
			for _, sw := range swaps {
				if strings.Contains(line, sw[0]) {
					sites = append(sites, site{f, i, sw[0], sw[1]})
					break
				}
			}
		}
	}
	const cap = 40
	totalSites := len(sites) // true pre-cap site count, for an honest "of N" in the tail
	capped := totalSites > cap
	if capped {
		sites = sites[:cap]
	}

	killed := 0
	type surv struct {
		name     string
		ln       int
		old, new string
	}
	var survived []surv
	for _, s := range sites {
		origB, _ := os.ReadFile(s.file)
		orig := string(origB)
		lines := splitKeepends(orig)
		lines[s.idx] = strings.Replace(lines[s.idx], s.old, s.new, 1)
		os.WriteFile(s.file, []byte(strings.Join(lines, "")), 0o644)
		rc, _, _ := runShell(drillCmd, mr, 600)
		if rc != 0 {
			killed++
		} else {
			survived = append(survived, surv{filepath.Base(s.file), s.idx + 1, strings.TrimSpace(s.old), strings.TrimSpace(s.new)})
		}
		os.WriteFile(s.file, []byte(orig), 0o644) // always restore
	}
	total := killed + len(survived)
	score := 1.0
	if total != 0 {
		score = float64(killed) / float64(total)
	}
	tail := ""
	if capped {
		tail = fmt.Sprintf("; sampled first %d of %d sites", cap, totalSites)
	}
	fmt.Printf("mutation drill %s: %d/%d killed (kill score %.2f)%s\n", filepath.Base(repo), killed, total, score, tail)
	for _, s := range survived {
		fmt.Printf("  SURVIVED  %s:%d  `%s` -> `%s`  (suite still green — weak coverage here)\n", s.name, s.ln, s.old, s.new)
	}
	if len(survived) == 0 {
		fmt.Println("  no surviving mutants in the sampled set — the suite kills every mutation tried.")
	}
	os.Exit(0)
}

// ── repair (the defect valve) ────────────────────────────────────────────────

func cmdRepair(repoArg, frozen, proposed, compileCmd, fromDir string) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	ledger, data := ledgerData(repo)
	gates := getMap(data, "gates")
	if compileCmd == "" {
		compileCmd = toStr(gates["compile"])
	}
	if compileCmd == "" {
		die("no compile gate (the ledger has no gates.compile; pass --compile)")
	}
	work := moduleRootDir(repo, data)
	if fromDir != "" {
		work, _ = filepath.Abs(fromDir)
	}
	if fi, e := os.Stat(work); e != nil || !fi.IsDir() {
		die("--from dir not found: " + work)
	}
	frozenP := frozen
	if !filepath.IsAbs(frozenP) {
		frozenP = filepath.Join(work, frozen)
	}
	if fi, e := os.Stat(frozenP); e != nil || fi.IsDir() {
		die("frozen file not found: " + frozenP)
	}
	if fi, e := os.Stat(proposed); e != nil || fi.IsDir() {
		die("proposed file not found: " + proposed)
	}

	// 1. trigger — the current tree must FAIL the compile gate
	beforeRC, _, _ := runShell(compileCmd, work, 600)
	if beforeRC == 0 {
		die("compile gate passes on the current tree — no toolchain defect to repair. " +
			"The valve admits ONLY compile/vet/race failures; a behavioral change uses re-describe.")
	}

	// 2. control — assertion-preservation diff. The assertion pattern is
	// stack-aware (the ledger's `stack:`), so the control does not FAIL OPEN on a
	// non-Go suite; an absent/unknown stack falls back to Go.
	stack := toStr(data["stack"])
	oldB, _ := os.ReadFile(frozenP)
	newB, _ := os.ReadFile(proposed)
	oldText, newText := string(oldB), string(newB)
	// Positional diff (mirrors Python's difflib.unified_diff): scan the +/- lines
	// for any assertion. A genuine change OR a swap of two distinct assertion
	// lines always surfaces a ± assertion line here — the LCS can keep at most one
	// of two lines whose relative order is inverted, so the other is emitted.
	changed := changedDiffLines(pySplitlines(oldText), pySplitlines(newText))
	if len(changed) == 0 {
		die("the proposed file is identical to the frozen file — nothing to repair")
	}
	for _, l := range changed {
		if assertLineRe(stack, l[1:]) {
			die("the proposed repair changes an assertion line — the valve forbids it " +
				"(harness/scaffolding/synchronization only; a behavioral change is re-describe):\n" +
				"  " + l)
		}
	}

	// 3. apply, then 4. re-gate the compile gate. Guard the frozen oracle against
	// an interrupt (SIGINT/SIGTERM) leaving it half-replaced; revert explicitly on
	// any failure, disarm only once the new bytes are committed.
	guard := newFileGuard(frozenP)
	disarm := guard.arm()
	if err := os.WriteFile(frozenP, []byte(newText), 0o644); err != nil {
		guard.restore()
		disarm()
		die(err.Error())
	}
	afterRC, afterOut, _ := runShell(compileCmd, work, 600)
	if afterRC != 0 {
		guard.restore() // revert
		disarm()
		t := afterOut
		if len(t) > 600 {
			t = t[len(t)-600:]
		}
		die(fmt.Sprintf("repair did not fix the compile gate (still exits %d); reverted.\n%s", afterRC, t))
	}
	disarm() // success — keep the new bytes

	newSha, _ := sha256File(frozenP)

	// 5a. keep the ledger self-consistent: re-pin the suite.oracles entry for the
	// repaired file to its new sha, so a subsequent `intentpkg check` passes without
	// a manual pin edit. A no-op when there is no matching oracle entry (e.g. the
	// minimal defect-valve fixture has no suite.oracles) — never an error.
	_ = updateOraclePin(ledger, filepath.Base(frozenP), newSha)

	// 5b. record a defect_fix entry in the ledger history
	entry := "  - kind: defect_fix\n" +
		fmt.Sprintf("    file: %s\n", filepath.Base(frozenP)) +
		fmt.Sprintf("    new_sha256: %s\n", newSha) +
		"    trigger: \"compile/vet failure (verbatim toolchain evidence)\"\n" +
		fmt.Sprintf("    evidence: \"`%s` exited %d before, 0 after\"\n", compileCmd, beforeRC) +
		"    control: \"assertion-preservation diff: only harness/scaffolding changed\"\n" +
		"    decided_by: operator\n" +
		"    date: null\n"
	_ = appendHistoryEntry(ledger, entry)
	fmt.Printf("defect valve: repaired %s (%d scaffolding line(s) changed); "+
		"compile gate now passes; defect_fix recorded in %s\n", filepath.Base(frozenP), len(changed), filepath.Base(ledger))
	fmt.Printf("  new oracle sha256: %s\n", newSha)
	fmt.Println("  next: re-gate the FULL suite (build/certify). The valve fixed the toolchain " +
		"defect; behavioral greenness is the build stage's gate.")
}

// ── evolve (steady-state loop) ───────────────────────────────────────────────

func cmdEvolve(repoArg string) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	if _, err := findLedger(repo); err != nil {
		die(err.Error())
	}
	self, err := os.Executable()
	if err != nil {
		die(err.Error())
	}
	name := filepath.Base(repo)
	fmt.Printf("evolve %s: sequencing spec-delta -> re-derive -> re-test -> build -> change set.\n", name)
	fmt.Println("\n[1/4] check — ratchet + freeze manifest + format")
	if runInherit(self, "check", repo) != 0 {
		die("check failed: a spec change must carry a change_event and a re-pinned " +
			"manifest_sha256 before it can evolve (the ratchet).")
	}
	fmt.Println("\n[2/4] re-derive + re-test (LLM handoff — the driver does not author):")
	fmt.Printf("  intentpkg bundle %s --role author --out /tmp/%s-evolve-author\n", repo, name)
	fmt.Printf("  intentpkg bundle %s/spec.md --role test --out /tmp/%s-evolve-test\n", repo, name)
	fmt.Println("  # diff intents by stable id (new/changed/unchanged/orphan); keep-and-flag orphans; re-freeze.")
	fmt.Println("\n[3/4] build gate — compile + behavioral + race + freeze pins")
	if runInherit(self, "build", repo) != 0 {
		die("build gate not satisfied")
	}
	fmt.Println("\n[4/4] change set")
	// Capture the diff ONLY from a real committed git baseline. Without one
	// (not a repo, or no commits yet) git writes a usage/error to stderr — never
	// paste that into the change set and never report it as a reviewable diff.
	cs := filepath.Join(repo, "EVOLVE-CHANGESET.md")
	var diffBody, note string
	if rc, _, _ := runShellArgs([]string{"git", "-C", repo, "rev-parse", "--verify", "--quiet", "HEAD"}); rc != 0 {
		note = "(no committed git baseline under " + repo + "; run `git init && git commit` to capture a reviewable diff)\n"
	} else if drc, dout, _ := runShellArgs([]string{"git", "-C", repo, "diff", "HEAD", "--", "spec.md", "tests", "e2e", "."}); drc != 0 {
		note = "(git diff failed; no diff captured)\n"
	} else if strings.TrimSpace(dout) == "" {
		note = "(working tree matches HEAD — nothing changed vs the last commit)\n"
	} else {
		diffBody = dout
	}
	body := diffBody
	if body == "" {
		body = note
	}
	content := "# EVOLVE change set\n\nOne reviewable set linking the spec delta, the ledger " +
		"(intents + change_event), the regenerated tests, and the code.\n\n" +
		"```diff\n" + body + "\n```\n"
	if err := os.WriteFile(cs, []byte(content), 0o644); err != nil {
		die(err.Error())
	}
	fmt.Printf("wrote %s\n", cs)
	// Honest accounting: the driver ran the mechanical gates (check + build) and
	// assembled the change set. The re-derivation and test regeneration in step
	// [2/4] are an LLM handoff the driver does NOT perform.
	fmt.Println("evolve: check + build gates passed; the change set was assembled.")
	if note != "" { // no real diff captured — surface the same three-way reason the file records
		fmt.Println("note: " + strings.TrimSpace(note))
	}
	fmt.Println("note: step [2/4] (spec re-derivation + test regeneration) is performed by your agent")
	fmt.Println("runtime, not the driver. Run it before the build gate can reflect a real spec change.")
}

// runInherit runs the driver binary as a child with inherited stdio and returns
// its exit code (mirrors subprocess.call with default stdio).
func runInherit(self string, args ...string) int {
	c := exec.Command(self, args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

// runShellArgs runs an argv directly (no shell), capturing combined output.
func runShellArgs(argv []string) (int, string, error) {
	c := exec.Command(argv[0], argv[1:]...)
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	err := c.Run()
	out := buf.String()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out, nil
		}
		return -1, out, err
	}
	return 0, out, nil
}

// ── thin stage helpers ───────────────────────────────────────────────────────

func cmdStage(repoArg, stage string) {
	repo, _ := filepath.Abs(repoArg)
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	name := filepath.Base(repo)
	switch stage {
	case "describe":
		fmt.Printf("describe %s: this prints the next step — the driver writes nothing.\n", name)
		fmt.Println("Generate the author bundle, then run the describe skill in your agent runtime:")
		fmt.Printf("  intentpkg bundle %s --role author --out /tmp/%s-author\n", repo, name)
		fmt.Println("  # then: open /tmp/<name>-author in an LLM agent (e.g. Claude Code); the AGENT")
		fmt.Println("  # surveys the repo and writes spec.md + the intent enumeration into the ledger.")
	case "test":
		if fi, e := os.Stat(filepath.Join(repo, "spec.md")); e != nil || fi.IsDir() {
			fmt.Fprintf(os.Stderr, "test %s: precondition NOT met — no spec.md (run describe first).\n", name)
			os.Exit(1)
		}
		fmt.Printf("test %s: this prints the next steps — the driver writes nothing.\n", name)
		fmt.Println("Generate the test + review bundles, then run the skills in your agent runtime:")
		fmt.Printf("  intentpkg bundle %s/spec.md --role test   --out /tmp/%s-test\n", repo, name)
		fmt.Printf("  intentpkg bundle %s/spec.md --role review --out /tmp/%s-review\n", repo, name)
		fmt.Println("  # the AGENT (test role) authors + freezes the suite; a fresh, different-family")
		fmt.Println("  # AGENT context (review role) reviews it. The driver does neither.")
	}
}

// ── verify ───────────────────────────────────────────────────────────────────

func cmdVerify() {
	root := driverRoot()
	run := filepath.Join(root, "regression", "run.sh")
	if fi, e := os.Stat(run); e != nil || fi.IsDir() {
		die("regression/run.sh not found")
	}
	fmt.Println("== intentpkg verify ==")
	fmt.Println("-- regression suite --")
	if rc := runInherit("bash", run); rc != 0 {
		dieCode("regression suite failed", rc)
	}

	man := filepath.Join(root, "regression", "oracles.sha1")
	if fi, e := os.Stat(man); e == nil && !fi.IsDir() {
		fmt.Println("-- oracle manifest --")
		bad := 0
		b, _ := os.ReadFile(man)
		for _, ln := range strings.Split(string(b), "\n") {
			ln = strings.TrimSpace(ln)
			if ln == "" || strings.HasPrefix(ln, "#") || !strings.Contains(ln, "  ") {
				continue
			}
			parts := strings.SplitN(ln, "  ", 2)
			h, p := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
			fp := filepath.Join(root, p)
			if fi, e := os.Stat(fp); e != nil || fi.IsDir() {
				fmt.Fprintf(os.Stderr, "  ✗ missing: %s\n", p)
				bad++
			} else if got, _ := sha256File(fp); got != h {
				fmt.Fprintf(os.Stderr, "  ✗ hash mismatch: %s\n", p)
				bad++
			}
		}
		if bad > 0 {
			dieCode(fmt.Sprintf("oracle manifest: %d problem(s)", bad), 1)
		}
		fmt.Println("  oracle manifest OK")
	} else {
		fmt.Println("-- oracle manifest -- (none; skipped)")
	}

	fmt.Println("-- bundle determinism + faithfulness (all roles) --")
	sample := filepath.Join(root, "trials", "kv", "spec.md")
	if fi, e := os.Stat(sample); e == nil && !fi.IsDir() {
		self, err := os.Executable()
		if err != nil {
			die(err.Error())
		}
		faithful := map[string]string{
			"skills/INVARIANTS.md":      filepath.Join(root, "skills", "INVARIANTS.md"),
			"domains/common.md":         filepath.Join(root, "domains", "common.md"),
			"domains/operators.md":      filepath.Join(root, "domains", "operators.md"),
			"domains/_stacks/go.md":     filepath.Join(root, "domains", "_stacks", "go.md"),
			"domains/_stacks/rust.md":   filepath.Join(root, "domains", "_stacks", "rust.md"),
			"domains/_stacks/python.md": filepath.Join(root, "domains", "_stacks", "python.md"),
			"domains/_stacks/ruby.md":   filepath.Join(root, "domains", "_stacks", "ruby.md"),
		}
		roles := []struct{ role, arg string }{
			{"author", "cli-tool"}, {"test", sample}, {"build", sample}, {"review", sample},
		}
		for _, rc := range roles {
			d, err := os.MkdirTemp("", "ipkg-verify-")
			if err != nil {
				die(err.Error())
			}
			a := filepath.Join(d, "a")
			bdir := filepath.Join(d, "b")
			for _, out := range []string{a, bdir} {
				c := exec.Command(self, "bundle", rc.arg, "--role", rc.role, "--out", out)
				c.Stdout = nil
				c.Stderr = os.Stderr
				if err := c.Run(); err != nil {
					os.RemoveAll(d)
					die(fmt.Sprintf("bundle %s failed: %v", rc.role, err))
				}
			}
			fa := relFileList(a)
			fb := relFileList(bdir)
			if !equalStrings(fa, fb) {
				os.RemoveAll(d)
				die(fmt.Sprintf("[%s] bundle file sets differ across runs (non-deterministic)", rc.role))
			}
			for _, rel := range fa {
				ab, _ := os.ReadFile(filepath.Join(a, filepath.FromSlash(rel)))
				bb, _ := os.ReadFile(filepath.Join(bdir, filepath.FromSlash(rel)))
				if !bytes.Equal(ab, bb) {
					os.RemoveAll(d)
					die(fmt.Sprintf("[%s] bundle content differs across runs: %s", rc.role, rel))
				}
			}
			for rel, src := range faithful {
				fp := filepath.Join(a, filepath.FromSlash(rel))
				if fi, e := os.Stat(fp); e == nil && !fi.IsDir() {
					ab, _ := os.ReadFile(fp)
					sb, _ := os.ReadFile(src)
					if !bytes.Equal(ab, sb) {
						os.RemoveAll(d)
						die(fmt.Sprintf("[%s] bundled %s is not byte-faithful to its source", rc.role, rel))
					}
				}
			}
			fmt.Printf("  %s: byte-identical + faithful (%d files)\n", rc.role, len(fa))
			os.RemoveAll(d)
		}
	} else {
		fmt.Println("  (no sample spec; skipped)")
	}
	fmt.Println("verify OK")
}

func relFileList(dir string) []string {
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
