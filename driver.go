// intentpkg (Go port) — the thin, judgment-free driver for the
// describe / test / build pipeline. Like the Python original it makes NO
// judgments and calls NO LLM: existence checks, a small YAML-subset read,
// content hashing, role-scoped file copying, process spawning, and byte-diffing.
//
// This is a behavioral-equivalence port: its byte-level output (bundles, the
// freeze manifest, build-lock, history entries) must match the Python driver
// exactly, because that output is pinned by sha256 across every trial. The
// regression suite and the differential battery (Python as oracle) are the
// acceptance gate.
//
// Verbs are being ported incrementally; an unported verb errors loudly rather
// than silently doing nothing. Currently wired: manifest.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

// versionFallback is the compiled-in driver version, used only when neither an
// -ldflags override nor a real module build tag is available (e.g. a plain
// `go build` of a working tree). Bump it on release so a tagged checkout never
// reports a stale number.
const versionFallback = "0.5.0"

// version, when set non-empty via `-ldflags "-X main.version=vX.Y.Z"`, is an
// explicit release stamp that takes precedence over everything else. It is left
// empty for an unstamped build so resolveVersion can consult the build info.
var version = ""

// resolveVersion picks the reported driver version. Precedence: an -ldflags
// override (explicit release stamp) wins; else a real module version from the
// build info (a `go install pkg@vX.Y.Z` or a tagged VCS build) is used; else the
// compiled-in fallback. The build-info inputs are parameters so the precedence
// logic has a test seam that does not depend on how the test binary was built.
func resolveVersion(ldflagsVersion, buildVersion string, buildOK bool) string {
	if ldflagsVersion != "" {
		return ldflagsVersion
	}
	if buildOK && buildVersion != "" && buildVersion != "(devel)" {
		return buildVersion
	}
	return versionFallback
}

// driverVersion resolves the version at runtime from the ldflags override and
// the embedded build info.
func driverVersion() string {
	buildVersion, buildOK := "", false
	if info, ok := debug.ReadBuildInfo(); ok {
		buildVersion, buildOK = info.Main.Version, true
	}
	return resolveVersion(version, buildVersion, buildOK)
}

func die(msg string) {
	fmt.Fprintf(os.Stderr, "intentpkg: error: %s\n", msg)
	os.Exit(1)
}

const usageText = `intentpkg — the thin, judgment-free driver for the
describe / test / build pipeline. It makes NO model calls: it assembles
role-scoped bundles, validates the artifact chain, and enforces the gates.
The actual DESCRIBE / TEST / BUILD authoring is done by an LLM agent runtime
(e.g. Claude Code) that reads the bundled skills — see GETTING_STARTED.md.

usage: intentpkg <verb> [args]

corpus + bundles (no execution):
  bundle <spec.md> --role <author|test|build|review> --out DIR [--target REPO] [--force]
                         assemble a role-scoped, redacted, deterministic bundle
                         (--force replaces a non-empty, non-bundle --out dir)
  check  <repo>          artifact-chain linter: ledger<->suite, ratchet, freeze pins
  manifest <repo>        print the freeze manifest (one line per intent) + its sha256
  verify                 run the regression suite (maintainer/CI; run inside a checkout)

stage helpers (print the next agent step; the agent does the authoring):
  describe <repo>        print the author-bundle command for the DESCRIBE stage
  test <repo>            print the test/review-bundle commands for the TEST stage

gates that EXECUTE the target repo's ledger commands via the shell (trust boundary —
run only on repos you trust or inside a sandbox; see SECURITY.md):
  build  <repo> [--no-review] [--skip-check] [--gate-timeout N]   compile + behavioral + race + freeze gate
  fidelity <repo>        the extraction round-trip measurement
  evolve <repo>          sequence the steady-state loop into one change set
  drill  <repo>          mutation kill-score for test strength
  repair <repo> --frozen F --proposed P [--compile CMD] [--from DIR]   the defect valve

other:
  version, --version, -v print the driver version
  help, --help, -h       print this help
`

func printUsage(w *os.File) {
	fmt.Fprint(w, usageText)
}

func sliceContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// pyRepr renders a Python repr() for the string values that reach error text,
// so unhappy-path stderr matches the Python driver (e.g. got 'cli-tool').
func pyRepr(s string) string {
	return "'" + s + "'"
}

// pyReprAny mirrors Python {!r} for the value types ledgers carry, so gate
// messages like "review verdict is None, need 'ready'" match byte-for-byte.
func pyReprAny(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return "'" + x + "'"
	case bool:
		if x {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(x)
	}
}

// outputEvidenceBad mirrors `x in (None, "", "{}")` for an evidence field.
func outputEvidenceBad(v any) bool {
	return v == nil || v == "" || v == "{}"
}

func dieCode(msg string, code int) {
	fmt.Fprintf(os.Stderr, "intentpkg: error: %s\n", msg)
	os.Exit(code)
}

func sha256Text(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// normalizeNewlines mirrors Python's universal-newline translation on text reads
// (Path.read_text): CRLF and lone CR become LF. Applied to text that becomes
// bundle content, so a CRLF-checkout spec/corpus produces byte-identical bundles
// (file hashing stays on raw bytes, matching Python's read_bytes). On an all-LF
// tree this is a no-op.
func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func sha256File(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return sha256Text(string(b)), nil
}

// pyStr renders a parsed scalar the way a Python f-string would, so manifest
// lines are byte-identical for the value types ledgers actually carry.
func pyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

// pyTruthy mirrors Python truthiness: nil/false/""/empty-collection are falsey,
// everything else (including a non-empty string like "false") is truthy. The
// parser yields a real bool for unquoted false, so a frozen ledger never trips
// the string-"false"-is-truthy trap; this preserves that exact behavior.
func pyTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

// mapField returns m[key] rendered as a string, or def if the key is absent
// (mirrors dict.get(key, default)).
func mapField(m map[string]any, key, def string) string {
	if v, ok := m[key]; ok {
		return pyStr(v)
	}
	return def
}

// renderManifest is the freeze-manifest payload: one stable plain-language line
// per intent, ledger order preserved, joined with "\n" plus a trailing "\n".
// Its sha256 is pinned at freeze; byte drift here breaks the ratchet on every
// frozen trial. Mirrors intentpkg.py's render_manifest exactly.
func renderManifest(intents []any) string {
	var lines []string
	for _, itAny := range intents {
		it, ok := itAny.(map[string]any)
		if !ok {
			continue
		}
		iid := mapField(it, "id", "?")
		desc := mapField(it, "description", "")
		tier := mapField(it, "tier", "?")
		badge := ""
		if pyTruthy(it["interpretation_dependent"]) {
			badge = " [interpretation-dependent]"
		}
		lines = append(lines, fmt.Sprintf("%s [%s] tier=%s%s", desc, iid, tier, badge))
	}
	return strings.Join(lines, "\n") + "\n"
}

// splitKeepends splits on "\n" keeping the terminator on each line, mirroring
// Python str.splitlines(keepends=True) for the LF markdown corpus.
func splitKeepends(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			out = append(out, s[i:])
			break
		}
		out = append(out, s[i:i+j+1])
		i += j + 1
	}
	return out
}

// sectionSlice returns the markdown section starting at `heading` (an exact
// "## x" line) up to the next same-level "## " heading or EOF; "" if absent.
func sectionSlice(text, heading string) string {
	lines := splitKeepends(text)
	start := -1
	for i, ln := range lines {
		if strings.TrimRight(ln, "\n") == heading {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for j := start + 1; j < len(lines); j++ {
		if strings.HasPrefix(lines[j], "## ") && !strings.HasPrefix(lines[j], "### ") {
			end = j
			break
		}
	}
	return strings.Join(lines[start:end], "")
}

// stripSection returns text with the `## heading` section removed. It removes
// the exact sliced block wherever it occurs (ReplaceAll), mirroring the Python
// text.replace(sec, "") — NOT a first-only replace.
func stripSection(text, heading string) string {
	sec := sectionSlice(text, heading)
	if sec == "" {
		return text
	}
	return strings.ReplaceAll(text, sec, "")
}

func findLedger(repo string) (string, error) {
	for _, c := range []string{
		filepath.Join(repo, "tests", "intent-map.yaml"),
		filepath.Join(repo, "intent-map.yaml"),
	} {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("no intent-map.yaml under %s (looked in tests/ and the repo root)", repo)
}

func cmdManifest(repoArg string) error {
	repo, err := filepath.Abs(repoArg)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(repo); err != nil || !fi.IsDir() {
		return fmt.Errorf("repo not found: %s", repo)
	}
	ledger, err := findLedger(repo)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(ledger)
	if err != nil {
		return err
	}
	data, err := parseYAML(string(b))
	if err != nil {
		return fmt.Errorf("could not parse %s: %v", ledger, err)
	}
	m, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("no parseable intent rows to render a manifest from")
	}
	intents, ok := m["intents"].([]any)
	if !ok || len(intents) == 0 {
		return fmt.Errorf("no parseable intent rows to render a manifest from")
	}
	text := renderManifest(intents)
	os.Stdout.WriteString(text)
	fmt.Fprintf(os.Stderr, "manifest_sha256: %s\n", sha256Text(text))
	return nil
}

// requireRepo returns the first positional (non-flag) argument, or dies.
func requireRepo(rest []string, verb string) string {
	for _, a := range rest {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	die(verb + ": a repo argument is required")
	return ""
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage(os.Stderr)
		os.Exit(1)
	}
	verb := args[0]
	rest := args[1:]

	switch verb {
	case "help", "--help", "-h":
		printUsage(os.Stdout)
		return
	case "version", "--version", "-v":
		fmt.Printf("intentpkg %s\n", driverVersion())
		return
	}

	// nextVal consumes the value after a `--flag value` form, with a bounds guard.
	nextVal := func(i *int, flag string) string {
		*i++
		if *i >= len(rest) {
			die(flag + ": missing value")
		}
		return rest[*i]
	}

	switch verb {
	case "bundle":
		out, role, target := "", "build", ""
		force := false
		var pos []string
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "--out":
				out = nextVal(&i, "--out")
			case strings.HasPrefix(a, "--out="):
				out = a[len("--out="):]
			case a == "--role":
				role = nextVal(&i, "--role")
			case strings.HasPrefix(a, "--role="):
				role = a[len("--role="):]
			case a == "--target":
				target = nextVal(&i, "--target")
			case strings.HasPrefix(a, "--target="):
				target = a[len("--target="):]
			case a == "--force":
				force = true
			default:
				pos = append(pos, a)
			}
		}
		if out == "" {
			die("bundle: --out is required")
		}
		spec := ""
		if len(pos) > 0 {
			spec = pos[0]
		}
		if err := writeBundle(spec, out, role, target, force); err != nil {
			die(err.Error())
		}
	case "check":
		cmdCheck(requireRepo(rest, "check"))
	case "verify":
		cmdVerify()
	case "manifest":
		if err := cmdManifest(requireRepo(rest, "manifest")); err != nil {
			die(err.Error())
		}
	case "fidelity":
		cmdFidelity(requireRepo(rest, "fidelity"))
	case "build":
		repo, noReview, skipCheck := "", false, false
		gateTimeout := 0
		parseTimeout := func(s string) {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil || n < 0 {
				die("build: --gate-timeout must be a non-negative integer (seconds)")
			}
			gateTimeout = n
		}
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "--no-review":
				noReview = true
			case a == "--skip-check":
				skipCheck = true
			case a == "--gate-timeout":
				parseTimeout(nextVal(&i, "--gate-timeout"))
			case strings.HasPrefix(a, "--gate-timeout="):
				parseTimeout(a[len("--gate-timeout="):])
			case !strings.HasPrefix(a, "-"):
				if repo == "" {
					repo = a
				}
			}
		}
		if repo == "" {
			die("build: a repo argument is required")
		}
		cmdBuild(repo, noReview, skipCheck, gateTimeout)
	case "describe", "test":
		cmdStage(requireRepo(rest, verb), verb)
	case "evolve":
		cmdEvolve(requireRepo(rest, "evolve"))
	case "drill":
		cmdDrill(requireRepo(rest, "drill"))
	case "repair":
		frozen, proposed, compileCmd, fromDir := "", "", "", ""
		var pos []string
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "--frozen":
				frozen = nextVal(&i, "--frozen")
			case strings.HasPrefix(a, "--frozen="):
				frozen = a[len("--frozen="):]
			case a == "--proposed":
				proposed = nextVal(&i, "--proposed")
			case strings.HasPrefix(a, "--proposed="):
				proposed = a[len("--proposed="):]
			case a == "--compile":
				compileCmd = nextVal(&i, "--compile")
			case strings.HasPrefix(a, "--compile="):
				compileCmd = a[len("--compile="):]
			case a == "--from":
				fromDir = nextVal(&i, "--from")
			case strings.HasPrefix(a, "--from="):
				fromDir = a[len("--from="):]
			default:
				pos = append(pos, a)
			}
		}
		if len(pos) == 0 {
			die("repair: a repo argument is required")
		}
		if frozen == "" || proposed == "" {
			die("repair: --frozen and --proposed are required")
		}
		cmdRepair(pos[0], frozen, proposed, compileCmd, fromDir)
	default:
		die(fmt.Sprintf("unknown verb %q", verb))
	}
}
