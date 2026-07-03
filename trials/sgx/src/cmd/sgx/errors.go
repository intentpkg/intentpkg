package main

import (
	"errors"
	"io"

	"example.com/sgx/internal/api"
	"example.com/sgx/internal/output"
)

// emitCommandError renders the error envelope to stdout and the Error:/
// Hint: lines to stderr per the spec's split-stream pattern. Returns the
// exit code the process should terminate with.
//
// For *api.APIError, the status_code on the envelope and the exit code
// both come from the wrapped HTTP status.
// For other errors (config load, etc.), status_code defaults to 0 and
// the exit code is 1 — the generic-api-error mapping.
func emitCommandError(stdout, stderr io.Writer, command string, err error, format output.Format) int {
	if err == nil {
		return 0
	}
	var apiErr *api.APIError
	if errors.As(err, &apiErr) {
		_ = output.EmitError(stdout, stderr, command, apiErr.Message, apiErr.StatusCode, format)
		if apiErr.Hint != "" {
			output.EmitHint(stderr, apiErr.Hint)
		}
		return apiErr.ExitCode()
	}
	_ = output.EmitError(stdout, stderr, command, err.Error(), 0, format)
	return 1
}
