package main

// check — the deterministic artifact-chain linter (no LLM). A faithful port of
// intentpkg.py's cmd_check and its helpers. Its fail-lines are byte-exact: the
// regression fixtures grep them, and build re-runs this as a precondition. It
// enforces the spec-hash ratchet, the oracle-pin + independent-manifest
// cross-check, intent<->test completeness by naming convention, the
// freeze-manifest ratchet, the extraction-fidelity gate, and the race-gate
// evidence requirement.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func mangle(intentID string) string { return strings.ReplaceAll(intentID, "-", "_") }

func isNewFormat(data map[string]any) bool {
	// `ledger_format` is an explicit, forward-compatible schema-version signal a
	// post-launch ledger may declare; the rest are the original key-sniff heuristics
	// (an unversioned pre-launch ledger has none of these and stays legacy).
	//
	// `history`, `change_events`, and `derivation` are deliberately NOT sniffed:
	// they are APPENDED by `intentpkg repair`/`evolve` to any ledger (legacy
	// included), so sniffing on them would silently flip a legacy ledger to
	// new-format after a repair and thereafter mis-lint it. Only structural,
	// authored-at-creation keys decide the format.
	for _, k := range []string{"ledger_format", "spec_sha256", "derivation_notice", "suite"} {
		if _, ok := data[k]; ok {
			return true
		}
	}
	return false
}

// testConv describes how a stack declares and names its intent tests, so the
// bidirectional completeness check generalizes beyond Go. The naming convention
// stays <prefix><intent_id>_<slug> with dashes mangled to underscores: Go uses
// Test_ (Test_<id>_<slug>); snake_case stacks use test_ (test_<id>_<slug>).
type testConv struct {
	ext    string              // source extension to scan: ".go", ".rs", ".py", ".rb"
	prefix string              // intent-test name prefix incl. separator: "Test_" / "test_"
	bare   string              // prefix without the trailing separator: "Test" / "test"
	exempt map[string]bool     // discovered names that need not map to an intent (e.g. Go's TestMain)
	strip  func(string) string // comment stripper for the language (C-style // /* */ vs hash #)
	isDecl func(trimmedLine string) (string, bool)
}

// rustTestDecl matches a Rust test-fn declaration line (after comment stripping):
// an optional `pub`/`async` then `fn test...(`. The `#[test]` attribute sits on a
// prior line; the convention names every intent test test_<id>_<slug>, so the
// name itself is the signal (helpers must not start with `test`).
var rustTestDecl = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?fn\s+(test[A-Za-z0-9_]*)\s*[(<]`)

// pythonTestDecl matches `def test...(` (optionally `async def`) — pytest/unittest.
var pythonTestDecl = regexp.MustCompile(`^(?:async\s+)?def\s+(test[A-Za-z0-9_]*)\s*\(`)

// rubyTestDecl matches `def test...` — minitest methods (parens optional in Ruby).
var rubyTestDecl = regexp.MustCompile(`^def\s+(test[A-Za-z0-9_]*)`)

// langConv returns the test convention for a stack. An unknown/empty language
// defaults to Go, preserving every pre-existing ledger's behavior unchanged.
func langConv(lang string) testConv {
	lang = strings.ToLower(strings.TrimSpace(lang)) // tolerate "Rust", " rust ", etc.
	reConv := func(ext string, re *regexp.Regexp, strip func(string) string) testConv {
		return testConv{
			ext: ext, prefix: "test_", bare: "test", exempt: map[string]bool{}, strip: strip,
			isDecl: func(s string) (string, bool) {
				if m := re.FindStringSubmatch(s); m != nil {
					return m[1], true
				}
				return "", false
			},
		}
	}
	switch lang {
	case "rust":
		return reConv(".rs", rustTestDecl, stripGoComments)
	case "python":
		return reConv(".py", pythonTestDecl, hashStripComments)
	case "ruby":
		return reConv(".rb", rubyTestDecl, hashStripComments)
	default: // go
		return testConv{
			ext: ".go", prefix: "Test_", bare: "Test", exempt: map[string]bool{"TestMain": true},
			strip: stripGoComments,
			isDecl: func(s string) (string, bool) {
				if strings.HasPrefix(s, "func Test") {
					return strings.TrimSpace(strings.SplitN(s[len("func "):], "(", 2)[0]), true
				}
				return "", false
			},
		}
	}
}

// hashStripComments removes `#` line comments (Python / Ruby) so a commented-out
// `def test…` is not counted. Like stripGoComments it is NOT string-literal aware
// (a `#` inside a string truncates that line) — harmless for the declaration
// anchor, which only ever fires on a line that begins with `def`.
func hashStripComments(src string) string {
	var b strings.Builder
	for _, line := range strings.Split(src, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// stripGoComments removes /* */ and // comments so a commented-out test fn is
// not counted. It is NOT string/rune-literal aware — exactly like the Python.
// It covers both Go and Rust (both use // line and /* */ block comments; Rust's
// /// and //! doc comments collapse under the // rule, which is fine here).
func stripGoComments(src string) string {
	var out []byte
	i, n := 0, len(src)
	for i < n {
		if i+1 < n && src[i] == '/' && src[i+1] == '*' {
			j := strings.Index(src[i+2:], "*/")
			if j == -1 {
				i = n
			} else {
				i = i + 2 + j + 2
			}
		} else if i+1 < n && src[i] == '/' && src[i+1] == '/' {
			j := strings.IndexByte(src[i:], '\n')
			if j == -1 {
				i = n
			} else {
				i = i + j
			}
		} else {
			out = append(out, src[i])
			i++
		}
	}
	return string(out)
}

// discoverTests returns every live intent-test function name under tree, per the
// stack's convention (replaces the Go-only goFuncs; conv=go reproduces it).
func discoverTests(tree string, conv testConv) map[string]bool {
	names := map[string]bool{}
	if _, err := os.Stat(tree); err != nil {
		return names
	}
	filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, conv.ext) {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, line := range strings.Split(conv.strip(string(b)), "\n") {
			if name, ok := conv.isDecl(strings.TrimSpace(line)); ok {
				names[name] = true
			}
		}
		return nil
	})
	return names
}

// discoverTestFiles returns the set of BASE filenames under tree that contain at
// least one intent-test declaration (per the stack's convention). It is the
// file-level analogue of discoverTests: the freeze-pin completeness check uses it
// to catch a second test file dropped into the tree that maps by naming but was
// never listed in suite.oracles (and so never hash-pinned).
func discoverTestFiles(tree string, conv testConv) map[string]bool {
	files := map[string]bool{}
	if _, err := os.Stat(tree); err != nil {
		return files
	}
	filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, conv.ext) {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, line := range strings.Split(conv.strip(string(b)), "\n") {
			if _, ok := conv.isDecl(strings.TrimSpace(line)); ok {
				files[filepath.Base(p)] = true
				break
			}
		}
		return nil
	})
	return files
}

// --- small dynamic-data accessors mirroring Python dict.get semantics ---

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func getMap(m map[string]any, key string) map[string]any {
	if mm, ok := m[key].(map[string]any); ok {
		return mm
	}
	return map[string]any{}
}

func historyList(data map[string]any) []any {
	if l, ok := data["history"].([]any); ok {
		return l
	}
	return nil
}

func firstKey(m map[string]any) string {
	for k := range m {
		return k
	}
	return ""
}

// underscoreInt matches an integer with PEP 515 single underscores between
// digit groups (e.g. 1_000, +1_000_000) — which Python's int() accepts but
// strconv.Atoi rejects.
var underscoreInt = regexp.MustCompile(`^[+-]?[0-9]+(_[0-9]+)+$`)

// pyInt mirrors a guarded int(x): returns (n, true) for an integer string
// (including PEP 515 underscore separators, matching Python), (0, false) — i.e.
// "None" — otherwise.
func pyInt(v any) (int, bool) {
	s := strings.TrimSpace(toStr(v))
	if underscoreInt.MatchString(s) {
		s = strings.ReplaceAll(s, "_", "")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func cmdCheck(repoArg string) {
	repo, err := filepath.Abs(repoArg)
	if err != nil {
		die(err.Error())
	}
	if fi, e := os.Stat(repo); e != nil || !fi.IsDir() {
		die("repo not found: " + repo)
	}
	ledger, e := findLedger(repo)
	if e != nil {
		die(e.Error())
	}
	textB, e := os.ReadFile(ledger)
	if e != nil {
		die(e.Error())
	}
	parsed, perr := parseYAML(string(textB))
	if perr != nil {
		die(fmt.Sprintf("could not parse %s: %v", ledger, perr))
	}
	data, ok := parsed.(map[string]any)
	if !ok {
		die(fmt.Sprintf("%s: top level is not a mapping", ledger))
	}

	var fails, notes []string
	addF := func(s string) { fails = append(fails, s) }
	addN := func(s string) { notes = append(notes, s) }

	// forward-compat: an optional top-level `ledger_format:` lets a post-launch
	// external ledger declare its schema version explicitly instead of relying on
	// key-sniffing. Its ABSENCE is unchanged behavior (unversioned; isNewFormat
	// decides). A present-but-unrecognized version is a note, never a failure — a
	// newer ledger is not rejected out of hand by an older driver.
	if lf, has := data["ledger_format"]; has {
		if lfs := strings.TrimSpace(pyStr(lf)); lfs == "1" {
			addN("ledger_format: 1 (declared schema version)")
		} else {
			addN(fmt.Sprintf("ledger_format: %s (unrecognized schema version — this driver "+
				"understands \"1\"; proceeding with current checks)", pyRepr(lfs)))
		}
	}

	if isNewFormat(data) {
		addN("ledger format: new (single-ledger schema)")

		moduleRoot := toStr(data["module_root"])
		if !pyTruthy(data["module_root"]) {
			addF("missing `module_root`")
			moduleRoot = "."
		}
		mr := moduleRoot
		if !filepath.IsAbs(moduleRoot) {
			mr = filepath.Join(repo, moduleRoot)
		}
		if _, e := os.Stat(mr); e != nil {
			mr = repo
		}

		suite := getMap(data, "suite")
		treeRel := "e2e"
		if v, ok := suite["tree"]; ok {
			if s, ok2 := v.(string); ok2 {
				treeRel = s
			}
		}
		tree := filepath.Join(mr, treeRel)

		var intents []any
		rawIntents := data["intents"]
		if pyTruthy(rawIntents) {
			if l, ok := rawIntents.([]any); ok {
				intents = l
			} else {
				addF("`intents` is not a list")
				intents = []any{}
			}
		} else {
			intents = []any{}
		}
		if len(intents) == 0 {
			addF("new-format ledger has no parseable intent rows " +
				"(empty/missing `intents`, or a parse drop)")
		}

		// ratchet: spec hash vs recorded spec_sha256
		specName := "spec.md"
		if pyTruthy(data["spec"]) {
			specName = toStr(data["spec"])
		}
		specFile := filepath.Join(mr, specName)
		if specSha, has := data["spec_sha256"]; has {
			if fi, e := os.Stat(specFile); e != nil || fi.IsDir() {
				addF(fmt.Sprintf("spec_sha256 recorded but spec file not found at %s", specFile))
			} else {
				actual, _ := sha256File(specFile)
				if actual != toStr(specSha) {
					anyChange, authorized := false, false
					for _, h := range historyList(data) {
						hm, ok := h.(map[string]any)
						if !ok {
							continue
						}
						if toStr(hm["kind"]) == "change_event" {
							anyChange = true
							if toStr(hm["spec_sha256"]) == actual {
								authorized = true
							}
						}
					}
					switch {
					case !anyChange:
						addF("spec content hash changed but no change_event in history " +
							"(the ratchet gate)")
					case !authorized:
						addF(fmt.Sprintf("spec changed but no change_event authorizes the new hash "+
							"%s... — record `spec_sha256: %s` on the "+
							"change_event (the ratchet authorizes exact content, not any edit)",
							actual[:12], actual))
					default:
						addN("spec hash differs from recorded; a change_event " +
							"authorizes the new hash (ratchet ok)")
					}
				}
			}
		}

		// bidirectional completeness via naming convention (stack-aware: the
		// ledger's top-level `stack:` selects the convention; absent/unknown = Go).
		rawStack := strings.ToLower(strings.TrimSpace(toStr(data["stack"])))
		conv := langConv(rawStack)
		if rawStack != "" && !sliceContains([]string{"go", "rust", "python", "ruby"}, rawStack) {
			addN(fmt.Sprintf("stack %s unrecognized — defaulting to Go test conventions (typo?)", pyRepr(rawStack)))
		}
		funcs := discoverTests(tree, conv)
		var intentIDs []string
		for _, itAny := range intents {
			it, ok := itAny.(map[string]any)
			if !ok {
				continue
			}
			iidVal, hasID := it["id"]
			if !pyTruthy(iidVal) || !hasID {
				addF("an intent row has no `id`")
				continue
			}
			iid := toStr(iidVal)
			intentIDs = append(intentIDs, iid)
			prefix := conv.prefix + mangle(iid)
			matched := false
			for fn := range funcs {
				if fn == prefix || strings.HasPrefix(fn, prefix+"_") {
					matched = true
					break
				}
			}
			if !matched {
				addF(fmt.Sprintf("intent %s: no matching %s%s_* in %s/", iid, conv.prefix, mangle(iid), treeRel))
			}
			if pyTruthy(it["interpretation_dependent"]) {
				hasAssu := false
				switch assu := it["assumptions"].(type) {
				case []any:
					for _, a := range assu {
						if strings.TrimSpace(pyStr(a)) != "" {
							hasAssu = true
							break
						}
					}
				case string:
					if strings.TrimSpace(assu) != "" {
						hasAssu = true
					}
				}
				if !hasAssu {
					addF(fmt.Sprintf("intent %s: interpretation_dependent but no assumptions[] "+
						"(log the documented default / answered question)", iid))
				}
			}
		}
		// every Test_ func maps to a live row (TestMain exempt) — sorted for
		// deterministic fail output (Python iterates a set).
		var fnNames []string
		for fn := range funcs {
			fnNames = append(fnNames, fn)
		}
		sort.Strings(fnNames)
		for _, fn := range fnNames {
			if conv.exempt[fn] {
				continue
			}
			body := fn
			if strings.HasPrefix(fn, conv.prefix) {
				body = fn[len(conv.prefix):]
			} else if strings.HasPrefix(fn, conv.bare) {
				body = fn[len(conv.bare):]
			}
			mapped := false
			for _, i := range intentIDs {
				if body == mangle(i) || strings.HasPrefix(body, mangle(i)+"_") {
					mapped = true
					break
				}
			}
			if !mapped {
				addF(fmt.Sprintf("test %s maps to no live intent row", fn))
			}
		}

		// oracle pins: ledger pin + independent regression/oracles.sha1 cross-check
		oracles, _ := suite["oracles"].([]any)
		manPins := map[string]string{}
		manFile := filepath.Join(driverRoot(), "regression", "oracles.sha1")
		if b, e := os.ReadFile(manFile); e == nil {
			for _, ln := range strings.Split(string(b), "\n") {
				t := strings.TrimSpace(ln)
				if t != "" && !strings.HasPrefix(t, "#") && strings.Contains(ln, "  ") {
					parts := strings.SplitN(ln, "  ", 2)
					manPins[strings.TrimSpace(parts[1])] = strings.TrimSpace(parts[0])
				}
			}
		}
		for _, oAny := range oracles {
			o, ok := oAny.(map[string]any)
			if !ok {
				continue
			}
			of := toStr(o["file"])
			oh := toStr(o["sha256"])
			if of != "" {
				fp := filepath.Join(tree, of)
				if fi, e := os.Stat(fp); e == nil && !fi.IsDir() {
					actual, _ := sha256File(fp)
					if actual != oh {
						addF(fmt.Sprintf("oracle pin mismatch: %s (ledger sha differs from file)", of))
					}
					if abs, e := filepath.Abs(fp); e == nil {
						if rel, e := filepath.Rel(driverRoot(), abs); e == nil && !strings.HasPrefix(rel, "..") {
							relPosix := filepath.ToSlash(rel)
							if mp, ok := manPins[relPosix]; ok && mp != actual {
								addF(fmt.Sprintf("oracle %s: file disagrees with the independent "+
									"regression/oracles.sha1 pin (coordinated edit?)", of))
							}
						}
					}
				} else {
					addF(fmt.Sprintf("oracle file missing: %s", of))
				}
			}
		}

		// freeze-pin completeness: every test file under the tree that declares an
		// intent test must be pinned in suite.oracles. The oracle loop above only
		// verifies files it LISTS; a second *_test file dropped into the tree would
		// map to intents by naming yet never be hash-checked (a silent drift hole).
		pinnedFiles := map[string]bool{}
		for _, oAny := range oracles {
			if o, ok := oAny.(map[string]any); ok {
				if of := toStr(o["file"]); of != "" {
					pinnedFiles[filepath.Base(of)] = true
				}
			}
		}
		var treeTestFiles []string
		for f := range discoverTestFiles(tree, conv) {
			treeTestFiles = append(treeTestFiles, f)
		}
		sort.Strings(treeTestFiles) // deterministic fail order
		for _, f := range treeTestFiles {
			if !pinnedFiles[f] {
				addF(fmt.Sprintf("test file %s under %s/ is not pinned in suite.oracles "+
					"(freeze incomplete)", f, treeRel))
			}
		}

		addN(fmt.Sprintf("intents: %d; test funcs: %d; oracle pins: %d",
			len(intentIDs), len(funcs), len(oracles)))

		// freeze manifest ratchet
		freeze := getMap(suite, "freeze")
		if pyTruthy(freeze["frozen_at"]) {
			pinned := ""
			if pyTruthy(freeze["manifest_sha256"]) {
				pinned = toStr(freeze["manifest_sha256"])
			}
			actualMh := sha256Text(renderManifest(intents))
			switch {
			case pinned == "" || strings.HasPrefix(pinned, "n/a"):
				shown := pinned
				if shown == "" {
					shown = "empty"
				}
				addF(fmt.Sprintf("suite.freeze.manifest_sha256 is unpinned "+
					"(%s) — run `intentpkg manifest` and pin it", pyRepr(shown)))
			case pinned != actualMh:
				anyChange, authorized := false, false
				for _, h := range historyList(data) {
					hm, ok := h.(map[string]any)
					if !ok {
						continue
					}
					if toStr(hm["kind"]) == "change_event" {
						anyChange = true
						if toStr(hm["manifest_sha256"]) == actualMh {
							authorized = true
						}
					}
				}
				switch {
				case !anyChange:
					addF("intent manifest changed since freeze without a change_event " +
						"(re-freeze: `intentpkg manifest`, update manifest_sha256, " +
						"record a change_event)")
				case !authorized:
					addF(fmt.Sprintf("intent manifest changed but no change_event authorizes the new "+
						"manifest hash %s... — record `manifest_sha256: "+
						"%s` on the change_event", actualMh[:12], actualMh))
				default:
					addN("manifest hash differs from freeze; a change_event authorizes it (ok)")
				}
			}
		}

		// extraction provenance fidelity gate. Arm it when the ledger declares
		// `provenance: extracted` OR when the fidelity block itself carries a
		// `candidate_total` (a measured round-trip): describe.md never emits a
		// `provenance:` field, so a real extraction's fidelity numbers would go
		// unvalidated if provenance were the only trigger. A note-only fidelity
		// block (no candidate_total, no provenance — the forward-build case) stays
		// unarmed and skipped, exactly as before.
		fidBlk, fidIsMap := data["fidelity"].(map[string]any)
		hasCandidateTotal := false
		if fidIsMap {
			_, hasCandidateTotal = fidBlk["candidate_total"]
		}
		if toStr(data["provenance"]) == "extracted" || hasCandidateTotal {
			fid, isMap := data["fidelity"].(map[string]any)
			if !isMap {
				addF("provenance: extracted but `fidelity` is not a block")
			} else {
				totV, totOk := pyInt(fid["candidate_total"])
				pasV, pasOk := pyInt(fid["passed"])
				gapsV, gapsOk := 0, true
				if cg, ex := fid["confirmed_gaps"]; ex && cg != nil {
					gapsV, gapsOk = pyInt(cg)
				}
				switch {
				case !totOk || totV <= 0:
					addF("fidelity.candidate_total must be a positive int " +
						"(extraction round-trip not run)")
				case !pasOk || !gapsOk:
					addF("fidelity.passed / confirmed_gaps must be ints")
				case pasV+gapsV != totV:
					addF(fmt.Sprintf("fidelity arithmetic: passed(%d)+confirmed_gaps(%d) "+
						"!= candidate_total(%d)", pasV, gapsV, totV))
				}
				ev, evIsStr := fid["evidence"].(string)
				if !(evIsStr && strings.TrimSpace(ev) != "") {
					addF("fidelity.evidence is empty (no verbatim round-trip output)")
				} else if totOk && totV != 0 && pasOk {
					// gaps renders "None" when non-int (mirrors Python's {gaps})
					gapsStr := "None"
					if gapsOk {
						gapsStr = strconv.Itoa(gapsV)
					}
					addN(fmt.Sprintf("extraction fidelity: %d/%d passed, %s confirmed gap(s)", pasV, totV, gapsStr))
				}
			}
		}

		// race gate evidence
		review := getMap(suite, "review")
		if pyTruthy(review["verdict"]) {
			addN("review verdict: " + pyStr(review["verdict"]))
		}
		raceOps := map[string]bool{"merges_responses": true, "tolerates_partial_failure": true, "times_out_in": true}
		raceTriggered := false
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
				if raceOps[key] {
					raceTriggered = true
				}
			}
		}
		if raceTriggered {
			rg := getMap(review, "race_gate")
			outRaw := rg["output"]
			outBad := outRaw == nil || outRaw == "" || outRaw == "{}"
			if !pyTruthy(rg["command"]) || pyStr(rg["exit_status"]) != "0" || outBad {
				addF("race gate is triggered (concurrency operators present) but " +
					"suite.review.race_gate lacks executed evidence — need command, " +
					"exit_status: 0, and pasted output, not just triggered_by")
			}
		}
	} else {
		addN("ledger format: legacy (tolerant subset — pre-migration trial)")
		mr := repo
		var intents []any
		if l, ok := data["intents"].([]any); ok && len(l) > 0 {
			intents = l
		} else {
			addF("legacy ledger has no `intents` list")
			intents = []any{}
		}
		seen := map[string]bool{}
		for _, itAny := range intents {
			it, ok := itAny.(map[string]any)
			if !ok {
				continue
			}
			tf := it["test_file"]
			iid := it["intent_id"]
			if !pyTruthy(tf) {
				addF(fmt.Sprintf("intent %s: no test_file", pyStr(iid)))
				continue
			}
			tfStr := toStr(tf)
			seen[tfStr] = true
			if fi, e := os.Stat(filepath.Join(mr, tfStr)); e != nil || fi.IsDir() {
				addF(fmt.Sprintf("intent %s: test_file %s not found under %s/", pyStr(iid), tfStr, filepath.Base(repo)))
			}
		}
		if len(seen) > 0 {
			if fi, e := os.Stat(filepath.Join(mr, "go.mod")); e != nil || fi.IsDir() {
				addN("note: no go.mod at module root (ok if a non-Go stack)")
			}
		}
		addN(fmt.Sprintf("intents: %d; test files referenced: %d", len(intents), len(seen)))
	}

	relLedger, _ := filepath.Rel(repo, ledger)
	fmt.Printf("check %s: %s\n", filepath.Base(repo), filepath.ToSlash(relLedger))
	for _, nt := range notes {
		fmt.Printf("  - %s\n", nt)
	}
	if len(fails) > 0 {
		fmt.Fprintf(os.Stderr, "check FAILED (%d problem(s)):\n", len(fails))
		for _, f := range fails {
			fmt.Fprintf(os.Stderr, "  ✗ %s\n", f)
		}
		os.Exit(1)
	}
	fmt.Println("check OK")
}
