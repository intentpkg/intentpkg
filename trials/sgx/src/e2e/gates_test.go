package sgxtest

// gates_test.go — method+path + flags intents for the gates group.
//
// covers:
//   method+path: sgx-functional-053 (list), 054 (get), 055 (rules),
//                056 (checks), 057 (pulse), [058 refs is parallel-fetch
//                — not declared in method+path intents]
//   flags:       sgx-functional-078 (list), 079 (pulse)
//
// every method+path intent carries requires_auth(api_key_header) + produces(json).
// runMethodPath / runUnknownFlag / runFlagInHelp helpers live in experiments_test.go.

import "testing"

// Test_sgx_functional_053_gates_list_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_053_gates_list_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-053",
		[]string{"gates", "list"},
		"gates.list", "/console/v1/gates")
}

// Test_sgx_functional_054_gates_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_054_gates_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-054",
		[]string{"gates", "get", "gate-abc"},
		"gates.get", "/console/v1/gates/gate-abc")
}

// Test_sgx_functional_055_gates_rules_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_055_gates_rules_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-055",
		[]string{"gates", "rules", "gate-abc"},
		"gates.rules", "/console/v1/gates/gate-abc/rules")
}

// Test_sgx_functional_056_gates_checks_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_056_gates_checks_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-056",
		[]string{"gates", "checks", "gate-abc"},
		"gates.checks", "/console/v1/gates/gate-abc/checks")
}

// Test_sgx_functional_057_gates_pulse_method_path —
// requires_auth(api_key_header), produces(json).
// special: depth-2 with TWO path-params (gate-id, rule-id).
func Test_sgx_functional_057_gates_pulse_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-057",
		[]string{"gates", "pulse", "gate-abc", "rule-xyz"},
		"gates.pulse", "/console/v1/gates/gate-abc/rules/rule-xyz/pulse_results")
}

// NOTE on gates.refs: the manifest carries sgx-functional-025 (the
// required-args rule fired on gates.refs) covered in
// required_args_test.go, but the method+path rule did NOT fire on
// gates.refs (it's the parallel-fetch case the cli-tool domain's
// commands.*.* binding misses — flagged in non_firing_rules under
// `commands-depth-1-binding-gap` and `primitive-parallel-fetch`). there
// is therefore no `*_method_path` test here for gates.refs — adding one
// would violate the skill's "do not invent intents the manifest doesn't
// carry" rule. when v8's domain layer adds a parallel-fetch rule, a new
// intent will appear and a test belongs here at that point.

// Test_sgx_functional_078_gates_list_flags — operator: exits_with(3).
func Test_sgx_functional_078_gates_list_flags(t *testing.T) {
	wantFlags := []string{
		"--type", "--type-reason", "--tags", "--id-type", "--include-archived",
	}
	runFlagInHelp(t, "sgx-functional-078",
		[]string{"gates", "list", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-078",
		[]string{"gates", "list", "--this-flag-does-not-exist"})
}

// Test_sgx_functional_079_gates_pulse_flags — operator: exits_with(3).
func Test_sgx_functional_079_gates_pulse_flags(t *testing.T) {
	wantFlags := []string{"--no-cuped", "--confidence"}
	runFlagInHelp(t, "sgx-functional-079",
		[]string{"gates", "pulse", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-079",
		[]string{"gates", "pulse", "g", "r", "--this-flag-does-not-exist"})
}

