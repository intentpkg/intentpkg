package sgxtest

// config_test.go — config.add flags intent.
//
// covers flags: sgx-functional-085 (config.add — --api-key REQUIRED,
// --base-url, --format).
//
// the four other config.* required-args intents (037 add, 038 remove,
// 039 use) live in required_args_test.go; config.list and config.current
// have no required-args / no flags entries in the manifest.

import (
	"testing"
)

// Test_sgx_functional_085_config_add_flags — operator: exits_with(3).
// scaffolds the flags-rule scaffold: every declared flag appears in
// --help; unknown flag exits 3; and the REQUIRED --api-key flag's
// absence causes a non-zero exit even when the positional `name` is
// present.
func Test_sgx_functional_085_config_add_flags(t *testing.T) {
	wantFlags := []string{"--api-key", "--base-url", "--format"}
	runFlagInHelp(t, "sgx-functional-085",
		[]string{"config", "add", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-085",
		[]string{"config", "add", "proj", "--this-flag-does-not-exist"})

	// REQUIRED-flag half: --api-key missing must error even with `name`.
	_, cfgEnv := withTempConfigDir(t)
	got := run(t, []string{"config", "add", "proj"}, cfgEnv, nil)
	if got.exitCode == 0 {
		t.Fatalf("intent sgx-functional-085: --api-key is required but config add succeeded without it. stdout:\n%s\nstderr:\n%s",
			string(got.stdout), string(got.stderr))
	}
}
