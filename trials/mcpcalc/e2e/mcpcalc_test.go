// Frozen e2e oracle for mcpcalc. TestMain builds the real binary once (the
// build gate); each behavioral test spawns that binary fresh, writes one or
// more newline-delimited JSON-RPC request lines to stdin, reads the response
// line(s) from stdout, decodes them, and asserts on the result/error. The
// reviewed copy IS the run copy (one canonical tree). Do not edit except via
// the ratchet or the audited defect valve.
package mcpcalc_e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var binPath string

// TestMain is the build gate: a compile/build failure here fails the whole
// package before any behavioral test runs. There is no long-running server to
// boot — mcpcalc speaks JSON-RPC over stdio and is spawned per test — so
// TestMain only builds the binary and then runs the suite. The structural
// "project builds" / "server starts" intents are covered here, not by a Test_
// row (a build check passes against any compiling stub, so it cannot be a
// non-vacuous behavioral test).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mcpcalc-bin")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(dir, "mcpcalc")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		os.Stderr.Write(out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// rpcResponse is the decoded JSON-RPC 2.0 response envelope. result is left as
// raw JSON so individual tests can decode it into the shape they assert on;
// error is decoded structurally so code/message are directly checkable.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// spawn runs the built binary, feeding `stdin` verbatim, and returns the raw
// stdout, raw stderr, and the process exit code. Each call is a fresh process;
// there is no shared state between tests.
func spawn(t *testing.T, stdin string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec failed: %v", err)
		}
	}
	return out.String(), errb.String(), code
}

// requestLines turns one or more JSON-RPC request objects into the
// newline-delimited stdin payload the server reads (one object per line).
func requestLines(reqs ...map[string]any) string {
	var b strings.Builder
	for _, r := range reqs {
		line, _ := json.Marshal(r)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// call sends a single JSON-RPC request and returns the single decoded response
// line. It fails the test if the server emitted no response line or a line that
// is not a JSON-RPC response object — the produces(json) scaffold for the wire.
func call(t *testing.T, req map[string]any) rpcResponse {
	t.Helper()
	out, errb, _ := spawn(t, requestLines(req))
	resps := decodeResponses(t, out, errb)
	if len(resps) != 1 {
		t.Fatalf("expected exactly 1 response line, got %d\nstdout:\n%s\nstderr:\n%s", len(resps), out, errb)
	}
	return resps[0]
}

// decodeResponses splits stdout into lines and decodes each non-blank line as a
// JSON-RPC response. A line that is not parseable JSON is a hard failure: the
// wire contract is one JSON object per line.
func decodeResponses(t *testing.T, stdout, stderr string) []rpcResponse {
	t.Helper()
	var resps []rpcResponse
	sc := bufio.NewScanner(strings.NewReader(stdout))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r rpcResponse
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("stdout line is not a JSON-RPC response object: %v\nline: %q\nstderr:\n%s", err, line, stderr)
		}
		resps = append(resps, r)
	}
	return resps
}

// mcpContent is the MCP tools/call result shape: a content array of typed items.
type mcpContent struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// callTool decodes a tools/call response's result into the MCP content shape,
// asserting it is a single text content item, and returns that text.
func callToolText(t *testing.T, resp rpcResponse) string {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("tools/call returned an error: code=%d message=%q", resp.Error.Code, resp.Error.Message)
	}
	if len(resp.Result) == 0 {
		t.Fatalf("tools/call returned no result")
	}
	var c mcpContent
	if err := json.Unmarshal(resp.Result, &c); err != nil {
		t.Fatalf("tools/call result is not the MCP content shape: %v\n%s", err, resp.Result)
	}
	if len(c.Content) != 1 {
		t.Fatalf("expected exactly 1 content item, got %d: %s", len(c.Content), resp.Result)
	}
	if c.Content[0].Type != "text" {
		t.Fatalf("content item type=%q, want text", c.Content[0].Type)
	}
	return c.Content[0].Text
}

// idEquals reports whether the response echoed back the integer request id.
func idEquals(raw json.RawMessage, want int) bool {
	var got int
	if err := json.Unmarshal(raw, &got); err != nil {
		return false
	}
	return got == want
}

// mcpcalc-functional-001 — initialize returns a result carrying protocolVersion,
// capabilities, and serverInfo (produces(json): the result parses as JSON and
// carries the required keys).
func Test_mcpcalc_functional_001_initialize_result_shape(t *testing.T) {
	resp := call(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{},
	})
	if resp.Error != nil {
		t.Fatalf("initialize returned an error: code=%d message=%q", resp.Error.Code, resp.Error.Message)
	}
	if !idEquals(resp.ID, 1) {
		t.Fatalf("initialize did not echo id 1: %s", resp.ID)
	}
	var r struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Capabilities    json.RawMessage `json:"capabilities"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resp.Result, &r); err != nil {
		t.Fatalf("initialize result is not a JSON object: %v\n%s", err, resp.Result)
	}
	if r.ProtocolVersion == "" {
		t.Fatalf("initialize result missing non-empty protocolVersion: %s", resp.Result)
	}
	if len(r.Capabilities) == 0 {
		t.Fatalf("initialize result missing capabilities: %s", resp.Result)
	}
	if r.ServerInfo.Name != "mcpcalc" {
		t.Fatalf("serverInfo.name=%q, want mcpcalc: %s", r.ServerInfo.Name, resp.Result)
	}
}

// mcpcalc-functional-002 — tools/list returns both add and echo, each with a
// name, description, and inputSchema (produces(json): the result parses as JSON
// and the tools array carries both fully-described tools).
func Test_mcpcalc_functional_002_tools_list_add_echo(t *testing.T) {
	resp := call(t, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{},
	})
	if resp.Error != nil {
		t.Fatalf("tools/list returned an error: code=%d message=%q", resp.Error.Code, resp.Error.Message)
	}
	var r struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &r); err != nil {
		t.Fatalf("tools/list result is not a JSON object: %v\n%s", err, resp.Result)
	}
	byName := map[string]bool{}
	for _, tool := range r.Tools {
		if tool.Name == "" {
			t.Fatalf("a tool has no name: %s", resp.Result)
		}
		if tool.Description == "" {
			t.Fatalf("tool %q has no description: %s", tool.Name, resp.Result)
		}
		if len(tool.InputSchema) == 0 {
			t.Fatalf("tool %q has no inputSchema: %s", tool.Name, resp.Result)
		}
		byName[tool.Name] = true
	}
	if !byName["add"] {
		t.Fatalf("tools/list missing the `add` tool: %s", resp.Result)
	}
	if !byName["echo"] {
		t.Fatalf("tools/list missing the `echo` tool: %s", resp.Result)
	}
}

// mcpcalc-functional-003 — calling add with two numbers returns a content
// result whose text is their sum (produces(json): the result parses as the MCP
// content shape and the text equals a+b).
func Test_mcpcalc_functional_003_add_returns_sum(t *testing.T) {
	resp := call(t, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "add",
			"arguments": map[string]any{"a": 2, "b": 3},
		},
	})
	text := callToolText(t, resp)
	if text != "5" {
		t.Fatalf("add(2,3) content text=%q, want \"5\"", text)
	}
}

// mcpcalc-functional-004 — calling echo with a string returns a content result
// whose text is that string (produces(json): the result parses as the MCP
// content shape and the text equals the input).
func Test_mcpcalc_functional_004_echo_returns_text(t *testing.T) {
	resp := call(t, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name":      "echo",
			"arguments": map[string]any{"text": "hello"},
		},
	})
	text := callToolText(t, resp)
	if text != "hello" {
		t.Fatalf("echo(\"hello\") content text=%q, want \"hello\"", text)
	}
}

// mcpcalc-functional-005 — a tools/call missing a required argument is rejected
// before execution with an error response whose message names the missing field
// (produces(json): the response parses as JSON and carries an error, not a
// content result; interpretation_dependent — the spec prose, not an operator,
// fixes that the message names the field). Drives the
// {input_without_required_field} path for both tools.
func Test_mcpcalc_functional_005_missing_required_arg_rejected(t *testing.T) {
	cases := []struct {
		tool    string
		args    map[string]any
		missing string
	}{
		{"add", map[string]any{"a": 2}, "b"},     // add missing b
		{"add", map[string]any{"b": 3}, "a"},     // add missing a
		{"echo", map[string]any{}, "text"},       // echo missing text
	}
	for _, tc := range cases {
		resp := call(t, map[string]any{
			"jsonrpc": "2.0", "id": 5, "method": "tools/call",
			"params": map[string]any{"name": tc.tool, "arguments": tc.args},
		})
		if resp.Error == nil {
			t.Fatalf("%s missing %q: expected an error response, got result %s", tc.tool, tc.missing, resp.Result)
		}
		// the missing field is rejected BEFORE execution: there must be no
		// content result alongside the error (no partial result).
		if len(resp.Result) != 0 && string(resp.Result) != "null" {
			t.Fatalf("%s missing %q: error response also carried a result %s (must reject before execution)", tc.tool, tc.missing, resp.Result)
		}
		// the error message names the missing field (spec prose contract).
		if !strings.Contains(resp.Error.Message, tc.missing) {
			t.Fatalf("%s missing %q: error message %q does not name the missing field", tc.tool, tc.missing, resp.Error.Message)
		}
	}
}

// mcpcalc-functional-006 — EOF on stdin makes the server exit cleanly with
// status 0 (exits_with(0): close stdin; assert exit 0). The contract is the
// clean shutdown of a *working* server on a clean end of input, so the test
// anchors the exit-0 to a request that was actually served before EOF — an
// empty stub that exits 0 without ever reading a request does not satisfy it
// (this is what keeps the exits_with(0) scaffold non-vacuous against the stub).
func Test_mcpcalc_functional_006_eof_exits_zero(t *testing.T) {
	// A served request followed by EOF: the server answers, then exits 0 on the
	// clean end of input. No panic, no non-zero exit on a clean EOF.
	out, errb, code := spawn(t, requestLines(map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "ping", "params": map[string]any{},
	}))
	if code != 0 {
		t.Fatalf("EOF after a served request: exit=%d, want 0\nstderr:\n%s", code, errb)
	}
	resps := decodeResponses(t, out, errb)
	if len(resps) != 1 || !idEquals(resps[0].ID, 6) {
		t.Fatalf("server did not serve the request before the clean EOF exit (got %d responses): %s", len(resps), out)
	}
	// And a clean EOF with nothing buffered after it is still exit 0 (the loop
	// stops reading and returns cleanly), with no spurious output.
	out, errb, code = spawn(t, requestLines(map[string]any{
		"jsonrpc": "2.0", "id": 16, "method": "ping", "params": map[string]any{},
	}))
	if code != 0 {
		t.Fatalf("second served request + EOF: exit=%d, want 0\nstderr:\n%s", code, errb)
	}
	if got := decodeResponses(t, out, errb); len(got) != 1 {
		t.Fatalf("expected exactly one response line before EOF, got %d: %s", len(got), out)
	}
}

// mcpcalc-protocol-001 — ping returns an empty result object, echoing the
// request id (interpretation_dependent: prose-only — the spec fixes the empty
// {} result and the id echo; no operator).
func Test_mcpcalc_protocol_001_ping_empty_result(t *testing.T) {
	resp := call(t, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "ping", "params": map[string]any{},
	})
	if resp.Error != nil {
		t.Fatalf("ping returned an error: code=%d message=%q", resp.Error.Code, resp.Error.Message)
	}
	if !idEquals(resp.ID, 7) {
		t.Fatalf("ping did not echo id 7: %s", resp.ID)
	}
	var obj map[string]any
	if err := json.Unmarshal(resp.Result, &obj); err != nil {
		t.Fatalf("ping result is not a JSON object: %v\n%s", err, resp.Result)
	}
	if len(obj) != 0 {
		t.Fatalf("ping result is not empty {}: %s", resp.Result)
	}
}

// mcpcalc-protocol-002 — an unknown method returns a JSON-RPC error with code
// -32601, never a crash or a success result (interpretation_dependent:
// prose-only — the spec fixes the method-not-found code).
func Test_mcpcalc_protocol_002_unknown_method_32601(t *testing.T) {
	out, errb, code := spawn(t, requestLines(map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "no/such/method", "params": map[string]any{},
	}))
	if code != 0 {
		t.Fatalf("unknown method should not crash: exit=%d\nstderr:\n%s", code, errb)
	}
	resps := decodeResponses(t, out, errb)
	if len(resps) != 1 {
		t.Fatalf("expected 1 response, got %d:\n%s", len(resps), out)
	}
	resp := resps[0]
	if resp.Error == nil {
		t.Fatalf("unknown method returned a success result, want an error: %s", resp.Result)
	}
	if resp.Error.Code != -32601 {
		t.Fatalf("unknown method error code=%d, want -32601", resp.Error.Code)
	}
	if len(resp.Result) != 0 && string(resp.Result) != "null" {
		t.Fatalf("unknown method returned both an error and a result %s", resp.Result)
	}
}

// mcpcalc-protocol-003 — an invalid or unparseable JSON-RPC request returns a
// JSON-RPC error with code -32600 without crashing, hanging, or closing the
// connection (interpretation_dependent: prose-only — the spec fixes the
// invalid-request code and the must-not-crash/hang/close behavior).
func Test_mcpcalc_protocol_003_invalid_request_32600(t *testing.T) {
	// Two bad lines (one unparseable JSON, one well-formed JSON that is not a
	// request object) followed by a valid request: the valid request still
	// gets a correct response, proving the loop kept reading and the
	// connection was not closed on a bad line.
	stdin := "this is not json\n" +
		"{\"jsonrpc\":\"2.0\"}\n" + // missing method: not a well-formed request
		requestLines(map[string]any{
			"jsonrpc": "2.0", "id": 99, "method": "ping", "params": map[string]any{},
		})

	type result struct {
		out, errb string
		code      int
	}
	done := make(chan result, 1)
	go func() {
		out, errb, code := spawn(t, stdin)
		done <- result{out, errb, code}
	}()

	var res result
	select {
	case res = <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("server hung on a malformed line (no exit within 10s)")
	}
	if res.code != 0 {
		t.Fatalf("malformed line should not crash: exit=%d\nstderr:\n%s", res.code, res.errb)
	}
	resps := decodeResponses(t, res.out, res.errb)
	// At least one -32600 error for the malformed input(s), and the trailing
	// valid ping must have been answered (the connection stayed open).
	var saw32600, sawPing bool
	for _, r := range resps {
		if r.Error != nil && r.Error.Code == -32600 {
			saw32600 = true
		}
		if r.Error == nil && idEquals(r.ID, 99) {
			sawPing = true
		}
	}
	if !saw32600 {
		t.Fatalf("no -32600 invalid-request error for the malformed lines:\n%s", res.out)
	}
	if !sawPing {
		t.Fatalf("valid ping after malformed lines was not answered (connection closed/hung?):\n%s", res.out)
	}
}

// mcpcalc-security-001 — internal failures collapse to a JSON-RPC error with
// code -32603 and a generic message; stack traces and implementation detail
// never cross the wire (interpretation_dependent: prose-only — the spec fixes
// the internal-error code and the no-leak floor). We probe with a tools/call
// whose argument types are wrong for `add` (non-numeric operands), which the
// server must surface as a controlled error envelope, never a panic crossing
// the wire and never an exposed stack trace.
func Test_mcpcalc_security_001_internal_error_no_leak(t *testing.T) {
	out, errb, code := spawn(t, requestLines(map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{
			"name":      "add",
			"arguments": map[string]any{"a": "not-a-number", "b": "also-not"},
		},
	}))
	if code != 0 {
		t.Fatalf("a bad-argument call must not crash the process: exit=%d\nstderr:\n%s", code, errb)
	}
	resps := decodeResponses(t, out, errb)
	if len(resps) != 1 {
		t.Fatalf("expected 1 response, got %d:\n%s", len(resps), out)
	}
	resp := resps[0]
	if resp.Error == nil {
		t.Fatalf("invalid operand types should yield an error envelope, not a success result: %s", resp.Result)
	}
	// the wire must not leak implementation detail: no Go stack-trace / panic /
	// source-path markers in the error message or data.
	wire := resp.Error.Message + " " + string(resp.Error.Data)
	for _, leak := range []string{"goroutine", "runtime.", ".go:", "panic:", "/home/", "0x"} {
		if strings.Contains(wire, leak) {
			t.Fatalf("error envelope leaks implementation detail (%q) over the wire: %s", leak, wire)
		}
	}
	// the error message is non-empty (a generic but present message).
	if strings.TrimSpace(resp.Error.Message) == "" {
		t.Fatalf("internal error carried an empty message")
	}
}
