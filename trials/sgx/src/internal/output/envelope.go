// Package output centralizes the JSON envelope shapes and the
// split-stream rendering discipline (machine JSON on stdout, human
// diagnostics on stderr).
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Format selects between json (indented), compact (single-line), and
// table. table is wired only for a subset of commands; commands that
// receive Format == "table" but aren't in that subset render as json.
type Format string

const (
	FormatJSON    Format = "json"
	FormatCompact Format = "compact"
	FormatTable   Format = "table"
)

// ValidFormat returns true for the three declared formats. Anything else
// is a flag-validation error and is rejected before the command runs.
func ValidFormat(s string) bool {
	switch Format(s) {
	case FormatJSON, FormatCompact, FormatTable:
		return true
	}
	return false
}

// SuccessEnvelope is the on-the-wire success shape:
// {ok, command, args, data, pagination}.
type SuccessEnvelope struct {
	OK         bool        `json:"ok"`
	Command    string      `json:"command"`
	Args       interface{} `json:"args,omitempty"`
	Data       interface{} `json:"data"`
	Pagination interface{} `json:"pagination,omitempty"`
}

// ErrorEnvelope is the on-the-wire error shape:
// {ok, command, error, status_code}.
type ErrorEnvelope struct {
	OK         bool   `json:"ok"`
	Command    string `json:"command"`
	Error      string `json:"error"`
	StatusCode int    `json:"status_code"`
}

// NewSuccess builds a SuccessEnvelope with ok=true.
func NewSuccess(command string, args interface{}, data interface{}, pagination interface{}) SuccessEnvelope {
	return SuccessEnvelope{
		OK:         true,
		Command:    command,
		Args:       args,
		Data:       data,
		Pagination: pagination,
	}
}

// NewError builds an ErrorEnvelope with ok=false.
func NewError(command, msg string, status int) ErrorEnvelope {
	return ErrorEnvelope{
		OK:         false,
		Command:    command,
		Error:      msg,
		StatusCode: status,
	}
}

// Render writes the envelope to w in the requested format. JSON and
// table use two-space indentation; compact uses one-line JSON without
// indentation. Table currently delegates to JSON for envelopes that
// don't have a wired table view — the spec says other commands silently
// fall back to JSON when --format table is passed.
func Render(w io.Writer, env interface{}, format Format) error {
	var buf bytes.Buffer
	switch format {
	case FormatCompact:
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env); err != nil {
			return err
		}
		// json.Encoder always appends a newline; trim it so compact is a
		// single line followed by exactly one final newline.
		out := bytes.TrimRight(buf.Bytes(), "\n")
		_, err := fmt.Fprintln(w, string(out))
		return err
	default:
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(env); err != nil {
			return err
		}
		_, err := w.Write(buf.Bytes())
		return err
	}
}
