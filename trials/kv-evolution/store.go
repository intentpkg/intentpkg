package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// store is the in-memory view of the key/value file.
type store map[string]string

// loadStore reads the JSON store at path. A missing file is an empty store,
// not an error (per spec ## config).
func loadStore(path string) (store, error) {
	s := store{}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return s, nil
}

// saveStore writes the store as JSON atomically: a temp file in the same
// directory followed by a rename, so a crash mid-write cannot corrupt it
// (spec ## patterns).
func saveStore(path string, s store) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kv-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}
