// Package api defines the APIError type used to carry HTTP-derived
// failures up to the cobra layer.
package api

import "fmt"

// APIError is the structured failure shape returned by the HTTP client
// on non-2xx responses (and by command code that wants to surface a
// specific exit code). cmd/sgx checks errors.As(err, *APIError) and
// uses ExitCode() to decide the process exit; the message and hint
// become the human stderr lines, status code populates the error
// envelope.
type APIError struct {
	StatusCode int
	Message    string
	Hint       string
}

// Error implements the error interface.
func (e *APIError) Error() string {
	return e.Message
}

// ExitCode maps the HTTP status to the sgx exit-code convention:
//
//	401, 403 → 2 (auth error)
//	404      → 4 (not found)
//	else     → 1 (generic api/network error)
//
// This is the rule the spec's exit_codes section locks in; deviating
// here would break sgx-functional-011/012/013.
func (e *APIError) ExitCode() int {
	switch e.StatusCode {
	case 401, 403:
		return 2
	case 404:
		return 4
	default:
		return 1
	}
}

// NewAuthError builds an APIError for a 401 with a credential-source hint.
func NewAuthError(msg string) *APIError {
	return &APIError{
		StatusCode: 401,
		Message:    msg,
		Hint:       "check your STATSIG_API_KEY env var, --api-key flag, or `sgx config current` for the active project api key",
	}
}

// NewForbiddenError builds an APIError for a 403 with a permissions hint.
func NewForbiddenError(msg string) *APIError {
	return &APIError{
		StatusCode: 403,
		Message:    msg,
		Hint:       "the api key may lack the permissions required for this endpoint",
	}
}

// NewNotFoundError builds an APIError for a 404. The hint argument lets
// the call site customize ("try `sgx experiments list`" vs. "try an
// older date — reports lag").
func NewNotFoundError(msg, hint string) *APIError {
	return &APIError{StatusCode: 404, Message: msg, Hint: hint}
}

// NewServerError builds an APIError for any non-mapped non-2xx response.
func NewServerError(status int, msg string) *APIError {
	return &APIError{StatusCode: status, Message: msg}
}

// Wrap converts a generic error into an APIError with status 0, so the
// exit-code mapping treats it as a generic transport failure (exit 1).
// Used for network-level failures where there's no HTTP status to read.
func Wrap(err error) *APIError {
	return &APIError{
		StatusCode: 0,
		Message:    fmt.Sprintf("network error: %v", err),
	}
}
