package config

import "os"

// Resolved captures the effective settings after walking the chains
// described in spec.md `## config`.
type Resolved struct {
	APIKey      string
	APIKeySrc   string // "flag" | "env" | "env-legacy" | "project" | "legacy" | ""
	BaseURL     string
	BaseURLSrc  string // "flag" | "env" | "project" | "default"
	Format      string
	FormatSrc   string // "flag" | "env" | "project" | "default"
	ProjectName string
	ProjectSrc  string // "flag" | "default" | "legacy" | ""
}

// DefaultBaseURL is the api host used when nothing in the chain has set
// one. The spec's `## api` declares this as the canonical address.
const DefaultBaseURL = "https://statsigapi.net"

// DefaultFormat is the default output format on both TTY and pipe.
const DefaultFormat = "json"

// Resolve walks the precedence chains for the api key, base url, format,
// and active project. Empty strings are treated as "unset" at every
// step (no field "wins" with an empty value).
//
// Credential chain  : flag → STATSIG_API_KEY → STATSIG_CONSOLE_KEY → project → legacy
// Base-url chain    : flag → SGX_BASE_URL    → project           → default
// Format chain      : flag → SGX_FORMAT      → project           → default
// Project chain     : --project flag → default_project → (none, fall through to legacy)
func Resolve(cfg *Config, apiKeyFlag, baseURLFlag, formatFlag, projectFlag string) Resolved {
	out := Resolved{
		BaseURL:    DefaultBaseURL,
		BaseURLSrc: "default",
		Format:     DefaultFormat,
		FormatSrc:  "default",
	}

	// Active project: --project beats default_project. If neither names
	// an existing project, we leave ProjectName empty and fall through
	// to legacy api_key further down.
	switch {
	case projectFlag != "":
		out.ProjectName = projectFlag
		out.ProjectSrc = "flag"
	case cfg != nil && cfg.DefaultProject != "":
		out.ProjectName = cfg.DefaultProject
		out.ProjectSrc = "default"
	}

	var activeProject *Project
	if cfg != nil && out.ProjectName != "" {
		if p, ok := cfg.Projects[out.ProjectName]; ok {
			cp := p
			activeProject = &cp
		}
	}

	// api key chain
	switch {
	case apiKeyFlag != "":
		out.APIKey, out.APIKeySrc = apiKeyFlag, "flag"
	case os.Getenv("STATSIG_API_KEY") != "":
		out.APIKey, out.APIKeySrc = os.Getenv("STATSIG_API_KEY"), "env"
	case os.Getenv("STATSIG_CONSOLE_KEY") != "":
		out.APIKey, out.APIKeySrc = os.Getenv("STATSIG_CONSOLE_KEY"), "env-legacy"
	case activeProject != nil && activeProject.APIKey != "":
		out.APIKey, out.APIKeySrc = activeProject.APIKey, "project"
	case cfg != nil && cfg.APIKey != "":
		// Legacy flat config fallback. Also note this as the project
		// when nothing else named one — sgx config current depends on
		// being able to report "(legacy)" as the source.
		out.APIKey, out.APIKeySrc = cfg.APIKey, "legacy"
		if out.ProjectName == "" {
			out.ProjectName = "(legacy)"
			out.ProjectSrc = "legacy"
		}
	}

	// base url chain
	switch {
	case baseURLFlag != "":
		out.BaseURL, out.BaseURLSrc = baseURLFlag, "flag"
	case os.Getenv("SGX_BASE_URL") != "":
		out.BaseURL, out.BaseURLSrc = os.Getenv("SGX_BASE_URL"), "env"
	case activeProject != nil && activeProject.BaseURL != "":
		out.BaseURL, out.BaseURLSrc = activeProject.BaseURL, "project"
	}

	// format chain
	switch {
	case formatFlag != "":
		out.Format, out.FormatSrc = formatFlag, "flag"
	case os.Getenv("SGX_FORMAT") != "":
		out.Format, out.FormatSrc = os.Getenv("SGX_FORMAT"), "env"
	case activeProject != nil && activeProject.Format != "":
		out.Format, out.FormatSrc = activeProject.Format, "project"
	}

	return out
}
