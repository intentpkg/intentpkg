package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGuardBundleOverwrite is the unit-level proof of the data-loss guard: an
// empty dir or a prior bundle (has MANIFEST.md) is replaceable; a non-empty
// non-bundle dir is refused unless --force is set.
func TestGuardBundleOverwrite(t *testing.T) {
	base := t.TempDir()

	empty := filepath.Join(base, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := guardBundleOverwrite(empty, false); err != nil {
		t.Errorf("empty dir should be replaceable, got %v", err)
	}

	prior := filepath.Join(base, "prior")
	if err := os.Mkdir(prior, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prior, "MANIFEST.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prior, "spec.md"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := guardBundleOverwrite(prior, false); err != nil {
		t.Errorf("a prior bundle (MANIFEST.md present) should be replaceable, got %v", err)
	}

	stranger := filepath.Join(base, "stranger")
	if err := os.Mkdir(stranger, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stranger, "important.txt"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := guardBundleOverwrite(stranger, false)
	if err == nil {
		t.Fatalf("guard should refuse a non-empty non-bundle dir")
	}
	if !strings.Contains(err.Error(), "refusing to overwrite non-bundle directory") {
		t.Errorf("wrong refusal message: %v", err)
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("refusal should mention --force: %v", err)
	}
	if err := guardBundleOverwrite(stranger, true); err != nil {
		t.Errorf("--force must override the guard, got %v", err)
	}
}

// TestWriteBundleForceGuard exercises the guard end-to-end through writeBundle:
// a re-bundle over a prior bundle is idempotent; bundling over a stranger's
// directory is refused (and leaves it intact) until --force is passed.
func TestWriteBundleForceGuard(t *testing.T) {
	base := t.TempDir()

	// author role needs no spec and reads the on-disk corpus (tests run from the
	// package dir, where skills/ + domains/ live).
	out := filepath.Join(base, "bundle")
	if err := writeBundle("", out, "author", "", false); err != nil {
		t.Fatalf("initial author bundle failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "MANIFEST.md")); err != nil {
		t.Fatalf("bundle did not write MANIFEST.md: %v", err)
	}
	// re-bundling over a prior bundle is allowed (it has MANIFEST.md)
	if err := writeBundle("", out, "author", "", false); err != nil {
		t.Fatalf("re-bundle over a prior bundle should succeed, got %v", err)
	}

	// a stranger's non-bundle directory is refused without --force and survives.
	nb := filepath.Join(base, "stranger")
	if err := os.Mkdir(nb, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(nb, "important.txt")
	if err := os.WriteFile(keep, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeBundle("", nb, "author", "", false); err == nil {
		t.Fatalf("writeBundle should refuse a non-bundle --out dir")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("refused bundle must not have deleted the stranger's file: %v", err)
	}
	// --force overrides: the stranger's dir is replaced by the bundle.
	if err := writeBundle("", nb, "author", "", true); err != nil {
		t.Fatalf("writeBundle --force should succeed, got %v", err)
	}
	if _, err := os.Stat(keep); !os.IsNotExist(err) {
		t.Errorf("--force should have replaced the dir (important.txt still present)")
	}
	if _, err := os.Stat(filepath.Join(nb, "MANIFEST.md")); err != nil {
		t.Errorf("--force bundle did not produce a bundle: %v", err)
	}
}
