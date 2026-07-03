package main

// The corpus (skills/ + domains/) is embedded so the binary is self-contained,
// but ON-DISK ALWAYS WINS: the kb instance indexes the on-disk markdown and the
// human edit->bundle loop edits it directly, so a detached binary uses the
// embedded copy only as a fallback. The embedded bytes are the exact committed
// bytes, so a clean tree produces byte-identical bundles either way; CI asserts
// the embedded sha == on-disk sha (see the bundle guard) so they cannot silently
// diverge. `all:` is required to include domains/_stacks (an underscore dir).

import (
	"embed"
	"os"
	"path/filepath"
)

//go:embed all:skills all:domains
var embeddedCorpus embed.FS

var (
	cachedRoot    string
	cachedRootSet bool
)

// driverRoot is the Go analogue of intentpkg.py's ROOT = Path(__file__).parent:
// the on-disk location of the corpus + harness. Prefer an explicit override,
// then the executable's dir, then the working dir. ROOT-relative non-corpus
// files (regression/, trials/) are read from here, guarded by existence checks
// exactly as the Python driver guards them.
func driverRoot() string {
	if cachedRootSet {
		return cachedRoot
	}
	cachedRoot = computeDriverRoot()
	cachedRootSet = true
	return cachedRoot
}

func computeDriverRoot() string {
	if r := os.Getenv("INTENTPKG_CORPUS"); r != "" {
		if abs, err := filepath.Abs(r); err == nil {
			return abs
		}
		return r
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		if dirHasCorpus(d) {
			return d
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func dirHasCorpus(dir string) bool {
	for _, p := range []string{
		filepath.Join(dir, "skills", "INVARIANTS.md"),
		filepath.Join(dir, "domains", "common.md"),
	} {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// readCorpus reads a corpus file (forward-slash relative path). On-disk wins;
// the embedded FS is the fallback for a detached binary.
func readCorpus(rel string) (string, error) {
	root := driverRoot()
	if dirHasCorpus(root) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		return normalizeNewlines(string(b)), err
	}
	b, err := embeddedCorpus.ReadFile(rel)
	return normalizeNewlines(string(b)), err
}
