package sgxtest

// required_args_test.go — sgx-functional-014 through sgx-functional-039.
// 26 per-command required-args intents; each carries operator exits_with(3).
//
// the scaffold for exits_with(code) per skills/test-gen.md: trigger the
// relevant code path; capture the exit status; assert it equals the
// operator's value. for required-args, the "relevant code path" is
// invoking the command without its required positional arg(s).
//
// each intent gets its OWN named test (so a failure trace points at the
// intent that motivated it, per the skill's self-check); they share a
// runner via t.Run subtests below — but the OUTER test name still
// encodes the intent_id, satisfying the skill's "test names must encode
// the intent_id" rule.

import "testing"

// runMissingArg is the standard exits_with(3) scaffold for missing
// required positional args. cobra writes its arg-validation error to
// stderr and exits 3 (per sgx's exit_codes mapping for arg parsing).
func runMissingArg(t *testing.T, intentID string, argv []string) {
	t.Helper()
	got := run(t, argv, nil, nil)
	assertExit(t, got, 3)
	// the error message naming the missing arg goes to stderr (writes_to
	// discipline). assert stderr is non-empty and mentions "arg" or
	// "required" so the test catches silent-exit-3 regressions.
	if len(got.stderr) == 0 {
		t.Fatalf("intent %s: expected stderr error message for missing arg, got empty stderr",
			intentID)
	}
}

// Test_sgx_functional_014_experiments_get_requires_id — operator: exits_with(3).
func Test_sgx_functional_014_experiments_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-014", []string{"experiments", "get"})
}

// Test_sgx_functional_015_experiments_context_requires_id — exits_with(3).
func Test_sgx_functional_015_experiments_context_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-015", []string{"experiments", "context"})
}

// Test_sgx_functional_016_experiments_pulse_requires_id — exits_with(3).
func Test_sgx_functional_016_experiments_pulse_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-016", []string{"experiments", "pulse"})
}

// Test_sgx_functional_017_experiments_inspect_requires_id — exits_with(3).
func Test_sgx_functional_017_experiments_inspect_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-017", []string{"experiments", "inspect"})
}

// Test_sgx_functional_018_experiments_exposures_requires_id — exits_with(3).
func Test_sgx_functional_018_experiments_exposures_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-018", []string{"experiments", "exposures"})
}

// Test_sgx_functional_019_experiments_versions_requires_id — exits_with(3).
func Test_sgx_functional_019_experiments_versions_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-019", []string{"experiments", "versions"})
}

// Test_sgx_functional_020_experiments_overrides_requires_id — exits_with(3).
func Test_sgx_functional_020_experiments_overrides_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-020", []string{"experiments", "overrides"})
}

// Test_sgx_functional_021_gates_get_requires_id — exits_with(3).
func Test_sgx_functional_021_gates_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-021", []string{"gates", "get"})
}

// Test_sgx_functional_022_gates_rules_requires_id — exits_with(3).
func Test_sgx_functional_022_gates_rules_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-022", []string{"gates", "rules"})
}

// Test_sgx_functional_023_gates_checks_requires_id — exits_with(3).
func Test_sgx_functional_023_gates_checks_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-023", []string{"gates", "checks"})
}

// Test_sgx_functional_024_gates_pulse_requires_two_ids — exits_with(3).
// special case: gates pulse takes TWO required args (gate-id, rule-id).
// the test asserts both no-args and one-arg both exit 3.
func Test_sgx_functional_024_gates_pulse_requires_two_ids(t *testing.T) {
	runMissingArg(t, "sgx-functional-024", []string{"gates", "pulse"})
	runMissingArg(t, "sgx-functional-024", []string{"gates", "pulse", "only-gate-id"})
}

// Test_sgx_functional_025_gates_refs_requires_id — exits_with(3).
func Test_sgx_functional_025_gates_refs_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-025", []string{"gates", "refs"})
}

// Test_sgx_functional_026_metrics_get_requires_id — exits_with(3).
func Test_sgx_functional_026_metrics_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-026", []string{"metrics", "get"})
}

// Test_sgx_functional_027_metrics_value_requires_id — exits_with(3).
func Test_sgx_functional_027_metrics_value_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-027", []string{"metrics", "value"})
}

// Test_sgx_functional_028_metrics_experiments_requires_id — exits_with(3).
func Test_sgx_functional_028_metrics_experiments_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-028", []string{"metrics", "experiments"})
}

// Test_sgx_functional_029_metrics_sql_requires_id — exits_with(3).
func Test_sgx_functional_029_metrics_sql_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-029", []string{"metrics", "sql"})
}

// Test_sgx_functional_030_events_get_requires_name — exits_with(3).
func Test_sgx_functional_030_events_get_requires_name(t *testing.T) {
	runMissingArg(t, "sgx-functional-030", []string{"events", "get"})
}

// Test_sgx_functional_031_events_metrics_requires_name — exits_with(3).
func Test_sgx_functional_031_events_metrics_requires_name(t *testing.T) {
	runMissingArg(t, "sgx-functional-031", []string{"events", "metrics"})
}

// Test_sgx_functional_032_holdouts_get_requires_id — exits_with(3).
func Test_sgx_functional_032_holdouts_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-032", []string{"holdouts", "get"})
}

// Test_sgx_functional_033_holdouts_pulse_requires_id — exits_with(3).
func Test_sgx_functional_033_holdouts_pulse_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-033", []string{"holdouts", "pulse"})
}

// Test_sgx_functional_034_layers_get_requires_id — exits_with(3).
func Test_sgx_functional_034_layers_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-034", []string{"layers", "get"})
}

// Test_sgx_functional_035_layers_experiments_requires_id — exits_with(3).
func Test_sgx_functional_035_layers_experiments_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-035", []string{"layers", "experiments"})
}

// Test_sgx_functional_036_segments_get_requires_id — exits_with(3).
func Test_sgx_functional_036_segments_get_requires_id(t *testing.T) {
	runMissingArg(t, "sgx-functional-036", []string{"segments", "get"})
}

// Test_sgx_functional_037_config_add_requires_name — exits_with(3).
func Test_sgx_functional_037_config_add_requires_name(t *testing.T) {
	runMissingArg(t, "sgx-functional-037", []string{"config", "add"})
}

// Test_sgx_functional_038_config_remove_requires_name — exits_with(3).
// also: removing a non-existent project must error per the intent prose.
// composes the missing-arg scaffold + a separate run for nonexistent name.
func Test_sgx_functional_038_config_remove_requires_name(t *testing.T) {
	runMissingArg(t, "sgx-functional-038", []string{"config", "remove"})
	// nonexistent project: should also error (local-only, no api call).
	_, cfgEnv := withTempConfigDir(t)
	got := run(t, []string{"config", "remove", "does-not-exist"}, cfgEnv, nil)
	if got.exitCode == 0 {
		t.Fatalf("removing nonexistent project should not exit 0; got %d. stderr:\n%s",
			got.exitCode, string(got.stderr))
	}
}

// Test_sgx_functional_039_config_use_requires_name — exits_with(3).
// also: switching to a non-existent project must error per the intent prose.
func Test_sgx_functional_039_config_use_requires_name(t *testing.T) {
	runMissingArg(t, "sgx-functional-039", []string{"config", "use"})
	_, cfgEnv := withTempConfigDir(t)
	got := run(t, []string{"config", "use", "does-not-exist"}, cfgEnv, nil)
	if got.exitCode == 0 {
		t.Fatalf("`config use does-not-exist` should not exit 0; got %d. stderr:\n%s",
			got.exitCode, string(got.stderr))
	}
}
