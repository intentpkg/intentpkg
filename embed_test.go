package main

// The embedded corpus must be byte-identical to the on-disk corpus, so a
// detached binary produces the same bundles as one run inside a checkout (where
// on-disk wins). This is the guard the README + CI rely on: it cannot silently
// drift. Runs from the package dir (repo root), where the on-disk corpus lives.

import (
	"bytes"
	"io/fs"
	"os"
	"testing"
)

func TestEmbeddedCorpusMatchesOnDisk(t *testing.T) {
	n := 0
	err := fs.WalkDir(embeddedCorpus, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		emb, err := embeddedCorpus.ReadFile(p)
		if err != nil {
			t.Errorf("read embedded %s: %v", p, err)
			return nil
		}
		disk, err := os.ReadFile(p) // p is a forward-slash path under the repo root
		if err != nil {
			t.Errorf("read on-disk %s: %v", p, err)
			return nil
		}
		if !bytes.Equal(emb, disk) {
			t.Errorf("embedded %s differs from on-disk copy (corpus drift — rebuild the binary)", p)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded corpus: %v", err)
	}
	if n == 0 {
		t.Fatal("embedded corpus is empty (the //go:embed directive matched nothing)")
	}
}
