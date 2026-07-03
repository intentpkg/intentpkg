package output

import (
	"fmt"
	"io"
)

// EmitSuccess writes a SuccessEnvelope to stdout. Callers select format
// via the Format arg; the discipline of the spec is that this writer is
// the *only* place that touches stdout for command output.
func EmitSuccess(stdout io.Writer, command string, args interface{}, data interface{}, pagination interface{}, format Format) error {
	return Render(stdout, NewSuccess(command, args, data, pagination), format)
}

// EmitError writes the ErrorEnvelope to stdout AND a duplicated human
// Error: line to stderr — per spec patterns split-stream output, both
// streams carry the failure: pipe consumers see structured JSON on
// stdout, humans see the Error: line on stderr.
func EmitError(stdout, stderr io.Writer, command, msg string, status int, format Format) error {
	if err := Render(stdout, NewError(command, msg, status), format); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Error: %s\n", msg)
	return nil
}

// EmitHint writes a `Hint: <text>` line to stderr only. Per spec the
// hint never appears on stdout (keeping the machine stream clean).
func EmitHint(stderr io.Writer, text string) {
	fmt.Fprintf(stderr, "Hint: %s\n", text)
}

// EmitTip writes a `tip: <text>` line to stderr only. Used by the
// depth-1 `exposures` command when no filter is supplied.
func EmitTip(stderr io.Writer, text string) {
	fmt.Fprintf(stderr, "tip: %s\n", text)
}

// EmitVerboseRequest writes a verbose-mode request trace line to stderr.
// Format: "> GET <url>" — the spec's `--verbose` pattern.
func EmitVerboseRequest(stderr io.Writer, method, url string) {
	fmt.Fprintf(stderr, "> %s %s\n", method, url)
}

// EmitVerboseResponse writes the response trace line to stderr.
// Format: "< <status> <text> (<elapsed>, <bytes>)".
func EmitVerboseResponse(stderr io.Writer, status int, statusText, elapsed string, bytes int) {
	fmt.Fprintf(stderr, "< %d %s (%s, %d bytes)\n", status, statusText, elapsed, bytes)
}
