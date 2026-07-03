// Package config implements the on-disk JSON config store at
// ~/.config/sgx/config.json with strict 0600/0700 file/dir modes, plus
// the credential / base-url / format resolution chain.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Project is one named entry in the projects map. Each project carries
// its api_key and optional base_url / format overrides.
type Project struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url,omitempty"`
	Format  string `json:"format,omitempty"`
}

// Config is the on-disk shape. Both modern and legacy shapes deserialize
// into this struct; on save we always write the modern shape (with the
// legacy APIKey field omitted unless it was loaded from a legacy file
// and no projects exist).
type Config struct {
	DefaultProject string             `json:"default_project,omitempty"`
	Projects       map[string]Project `json:"projects,omitempty"`
	// Legacy flat-config api_key. Kept for read-back of pre-multi-project
	// configs the spec calls out as "still readable".
	APIKey string `json:"api_key,omitempty"`
}

// Dir returns the resolved config directory: $XDG_CONFIG_HOME/sgx if
// XDG_CONFIG_HOME is set, else $HOME/.config/sgx.
func Dir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "sgx")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sgx")
}

// Path returns the absolute path to config.json.
func Path() string {
	return filepath.Join(Dir(), "config.json")
}

// Load reads the config file. A missing file returns an empty Config and
// no error — first-time users never see a crash from this path (the
// load-semantics intent sgx-functional-088 hinges on this).
func Load() (*Config, error) {
	path := Path()
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &Config{Projects: map[string]Project{}}, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Projects == nil {
		cfg.Projects = map[string]Project{}
	}
	return &cfg, nil
}

// Save writes the config back with mode 0600. The parent directory is
// created with mode 0700 if missing. Both modes are required by the
// 088 file-permissions test (and by sgx-security-001 by extension).
func Save(cfg *Config) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	// Belt-and-braces: if the dir already existed with looser modes,
	// tighten it. This matters when HOME points at a tempdir created by
	// the test harness with default perms.
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("chmod dir %s: %w", dir, err)
	}
	// Drop legacy field from on-disk shape when projects exist — saving
	// canonicalizes to the modern shape.
	out := *cfg
	if len(out.Projects) > 0 {
		out.APIKey = ""
	}
	b, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(Path(), b, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", Path(), err)
	}
	return nil
}

// IsLegacy reports whether the loaded config came from a legacy flat
// shape (top-level api_key, no projects map).
func (c *Config) IsLegacy() bool {
	return len(c.Projects) == 0 && c.APIKey != ""
}
