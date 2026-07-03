package sgxtest

// help_version_test.go — version command + root help + 8 group helps.
// covers sgx-functional-001 through sgx-functional-010.
// every test asserts exits_with(0); the version test additionally asserts
// produces(json) and writes_to(stdout) for the envelope payload.

import (
	"bytes"
	"testing"
)

// Test_sgx_functional_001_version — operators: exits_with(0), produces(json).
// `sgx version` must emit `{version, go_version, os, arch}` wrapped in the
// SuccessEnvelope on stdout. envelope command field is the bare `version`
// (depth-1, not dotted).
func Test_sgx_functional_001_version(t *testing.T) {
	got := run(t, []string{"version"}, nil, nil)
	assertExit(t, got, 0)
	env := assertSuccessEnvelope(t, got, "version")
	data, _ := env["data"].(map[string]any)
	if data == nil {
		t.Fatalf("version envelope.data is missing or not an object: %v", env["data"])
	}
	for _, key := range []string{"version", "go_version", "os", "arch"} {
		if _, ok := data[key]; !ok {
			t.Errorf("version data missing field %q. data=%v", key, data)
		}
	}
}

// Test_sgx_functional_002_root_help — operator: exits_with(0).
// `sgx --help` lists every top-level command group plus the depth-1
// top-level commands. asserts each name appears in stdout.
func Test_sgx_functional_002_root_help(t *testing.T) {
	got := run(t, []string{"--help"}, nil, nil)
	assertExit(t, got, 0)
	wantGroups := []string{
		"experiments", "gates", "metrics", "events", "holdouts",
		"layers", "segments", "config",
	}
	wantDepth1 := []string{"exposures", "reports", "audit", "overview", "version"}
	for _, name := range append(wantGroups, wantDepth1...) {
		if !bytes.Contains(got.stdout, []byte(name)) {
			t.Errorf("root --help did not mention %q. stdout:\n%s", name, string(got.stdout))
		}
	}
}

// helper for group-help tests below — keeps each per-group test thin.
func assertGroupHelp(t *testing.T, group string, subcommands []string) {
	t.Helper()
	got := run(t, []string{group, "--help"}, nil, nil)
	assertExit(t, got, 0)
	for _, sub := range subcommands {
		if !bytes.Contains(got.stdout, []byte(sub)) {
			t.Errorf("`sgx %s --help` did not mention subcommand %q. stdout:\n%s",
				group, sub, string(got.stdout))
		}
	}
}

// Test_sgx_functional_003_experiments_help — operator: exits_with(0).
func Test_sgx_functional_003_experiments_help(t *testing.T) {
	assertGroupHelp(t, "experiments", []string{
		"list", "get", "context", "pulse", "inspect",
		"exposures", "versions", "overrides",
	})
}

// Test_sgx_functional_004_gates_help — operator: exits_with(0).
func Test_sgx_functional_004_gates_help(t *testing.T) {
	assertGroupHelp(t, "gates", []string{
		"list", "get", "rules", "checks", "pulse", "refs",
	})
}

// Test_sgx_functional_005_metrics_help — operator: exits_with(0).
func Test_sgx_functional_005_metrics_help(t *testing.T) {
	assertGroupHelp(t, "metrics", []string{
		"list", "get", "value", "values", "experiments", "sql", "sources",
	})
}

// Test_sgx_functional_006_events_help — operator: exits_with(0).
func Test_sgx_functional_006_events_help(t *testing.T) {
	assertGroupHelp(t, "events", []string{"list", "get", "metrics", "catalog"})
}

// Test_sgx_functional_007_holdouts_help — operator: exits_with(0).
func Test_sgx_functional_007_holdouts_help(t *testing.T) {
	assertGroupHelp(t, "holdouts", []string{"list", "get", "pulse"})
}

// Test_sgx_functional_008_layers_help — operator: exits_with(0).
func Test_sgx_functional_008_layers_help(t *testing.T) {
	assertGroupHelp(t, "layers", []string{"list", "get", "experiments"})
}

// Test_sgx_functional_009_segments_help — operator: exits_with(0).
func Test_sgx_functional_009_segments_help(t *testing.T) {
	assertGroupHelp(t, "segments", []string{"list", "get"})
}

// Test_sgx_functional_010_config_help — operator: exits_with(0).
func Test_sgx_functional_010_config_help(t *testing.T) {
	assertGroupHelp(t, "config", []string{"add", "remove", "list", "use", "current"})
}
