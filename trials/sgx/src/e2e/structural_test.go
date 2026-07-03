package sgxtest

// structural_test.go — sgx-structural-001 through sgx-structural-003.
// build success, no placeholder code, binary exists.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot returns the absolute path to the sgx repo root by walking up
// from the tests dir until a go.mod is found.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skipf("no go.mod found walking up from %s — repo not yet built", wd)
	return ""
}

// Test_sgx_structural_001_builds — operator: exits_with(0).
// scaffolding: run `make build`, assert exit 0.
func Test_sgx_structural_001_builds(t *testing.T) {
	root := repoRoot(t)
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make not on PATH")
	}
	cmd := exec.Command("make", "build")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make build failed (intent sgx-structural-001): %v\noutput:\n%s", err, string(out))
	}
}

// Test_sgx_structural_002_no_placeholder — interpretation_dependent.
// no operator in manifest; best-effort prose-derived test scans *.go
// files for TODO/FIXME/stub markers, excluding vendor and _test.go.
func Test_sgx_structural_002_no_placeholder(t *testing.T) {
	root := repoRoot(t)
	markers := []string{"TODO", "FIXME", "XXX", "unimplemented", "panic(\"not implemented\")"}
	var offenders []string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			name := info.Name()
			if name == "vendor" || name == ".git" || name == "tests" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(b)
		for _, m := range markers {
			if strings.Contains(content, m) {
				offenders = append(offenders, path+": "+m)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk error: %v", walkErr)
	}
	if len(offenders) > 0 {
		t.Fatalf("placeholder markers found (intent sgx-structural-002):\n%s",
			strings.Join(offenders, "\n"))
	}
}

// Test_sgx_structural_003_binary_exists — operator: exits_with(0).
// scaffolding: after build, check that a runnable binary exists at one
// of the expected paths and is executable.
func Test_sgx_structural_003_binary_exists(t *testing.T) {
	bp := binaryPath(t)
	if bp == "" {
		t.Fatal("no runnable sgx binary at ./sgx or ./bin/sgx (intent sgx-structural-003)")
	}
	info, err := os.Stat(bp)
	if err != nil {
		t.Fatalf("stat %s: %v", bp, err)
	}
	if info.Mode()&0111 == 0 {
		t.Fatalf("%s exists but is not executable (mode %s)", bp, info.Mode())
	}
}
