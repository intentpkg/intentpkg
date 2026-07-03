// mcpcalc — a minimal MCP server (JSON-RPC 2.0 over stdio).
// Implements spec.md; the frozen e2e suite is the contract.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
)

// rpcRequest is the decoded JSON-RPC 2.0 request envelope.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// rpcResponse is the JSON-RPC 2.0 response envelope.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// toolContent is the MCP tools/call result shape.
type toolContent struct {
	Content []contentItem `json:"content"`
}

type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// toolDef describes a tool for tools/list.
type toolDef struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"inputSchema"`
}

var tools = []toolDef{
	{
		Name:        "add",
		Description: "returns the sum of two numbers",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"a": map[string]interface{}{"type": "number"},
				"b": map[string]interface{}{"type": "number"},
			},
			"required": []string{"a", "b"},
		},
	},
	{
		Name:        "echo",
		Description: "returns the text it was given",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"text": map[string]interface{}{"type": "string"},
			},
			"required": []string{"text"},
		},
	},
}

func writeResponse(w *bufio.Writer, resp rpcResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		// Fallback: write a minimal internal error (should never happen).
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal error"}}`)
		w.WriteByte('\n')
		w.Flush()
		return
	}
	w.Write(data)
	w.WriteByte('\n')
	w.Flush()
}

func errorResponse(id json.RawMessage, code int, msg string) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	}
}

func handleInitialize(id json.RawMessage) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo": map[string]interface{}{
				"name":    "mcpcalc",
				"version": "0.1.0",
			},
		},
	}
}

func handleToolsList(id json.RawMessage) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  map[string]interface{}{"tools": tools},
	}
}

func handleToolsCall(id json.RawMessage, params json.RawMessage) rpcResponse {
	var p struct {
		Name      string                 `json:"name"`
		Arguments map[string]interface{} `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return errorResponse(id, -32600, "invalid params")
	}

	switch p.Name {
	case "add":
		aVal, aOk := p.Arguments["a"]
		bVal, bOk := p.Arguments["b"]
		if !aOk {
			return errorResponse(id, -32602, "missing required argument: a")
		}
		if !bOk {
			return errorResponse(id, -32602, "missing required argument: b")
		}
		aNum, aIsNum := toFloat64(aVal)
		bNum, bIsNum := toFloat64(bVal)
		if !aIsNum || !bIsNum {
			return errorResponse(id, -32602, "argument type error: a and b must be numbers")
		}
		sum := aNum + bNum
		text := formatNumber(sum)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result:  toolContent{Content: []contentItem{{Type: "text", Text: text}}},
		}

	case "echo":
		textVal, textOk := p.Arguments["text"]
		if !textOk {
			return errorResponse(id, -32602, "missing required argument: text")
		}
		textStr, isStr := textVal.(string)
		if !isStr {
			return errorResponse(id, -32602, "argument type error: text must be a string")
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result:  toolContent{Content: []contentItem{{Type: "text", Text: textStr}}},
		}

	default:
		return errorResponse(id, -32601, fmt.Sprintf("unknown tool: %s", p.Name))
	}
}

// toFloat64 converts a JSON-decoded number value (float64) to float64.
// JSON numbers decoded into interface{} come as float64.
func toFloat64(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// formatNumber formats a float64 as an integer string if it has no fractional
// part, otherwise as a decimal.
func formatNumber(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%g", f)
}

func isValidRequest(req rpcRequest) bool {
	return req.JSONRPC == "2.0" && req.Method != ""
}

func dispatch(req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return handleInitialize(req.ID)
	case "tools/list":
		return handleToolsList(req.ID)
	case "tools/call":
		return handleToolsCall(req.ID, req.Params)
	case "ping":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]interface{}{},
		}
	default:
		return errorResponse(req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}

func main() {
	// Confine all diagnostic output to stderr.
	log.SetOutput(os.Stderr)

	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)

	for {
		line, err := reader.ReadString('\n')
		if len(line) == 0 && err != nil {
			// EOF or read error with no data — clean exit.
			os.Exit(0)
		}

		// Try to parse as JSON-RPC request.
		var raw map[string]json.RawMessage
		if jsonErr := json.Unmarshal([]byte(line), &raw); jsonErr != nil {
			// Unparseable JSON.
			writeResponse(writer, errorResponse(json.RawMessage("null"), -32600, "parse error"))
			continue
		}

		// Decode into the request struct.
		var req rpcRequest
		if jsonErr := json.Unmarshal([]byte(line), &req); jsonErr != nil || !isValidRequest(req) {
			// Well-formed JSON but not a valid JSON-RPC request.
			id := raw["id"]
			if id == nil {
				id = json.RawMessage("null")
			}
			writeResponse(writer, errorResponse(id, -32600, "invalid request"))
			continue
		}

		resp := dispatch(req)
		writeResponse(writer, resp)
	}
}
