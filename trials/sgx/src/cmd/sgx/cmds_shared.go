package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"

	"github.com/spf13/cobra"

	"example.com/sgx/internal/client"
)

// exactArgs is the standard required-positional-args validator used by
// every depth-2 command that takes ids. It is a thin alias for
// cobra.ExactArgs; the human-readable diagnostic for a count violation is
// printed centrally by Execute (every command sets SilenceErrors:true, so
// cobra does not print it itself). The required-args intents
// (sgx-functional-014..039) assert a non-empty stderr message + exit 3 for
// a missing required positional arg, both satisfied by that central path.
func exactArgs(n int) cobra.PositionalArgs {
	return cobra.ExactArgs(n)
}

// errSeeEnvelope is the sentinel returned by a RunE after it has already
// emitted its error envelope (stdout) + human Error/Hint lines (stderr)
// and recorded the process exit code in exitOverride. Returning a non-nil
// error makes cobra exit non-zero; Execute reads exitOverride for the
// actual code.
func errSeeEnvelope() error { return errors.New("see error envelope") }

// fetchOne issues a single GET (no pagination) and renders the success
// envelope, or emits the error envelope + records the exit code. It is the
// fetch+render+envelope spine shared by every "get one resource" command.
func fetchOne(command, path string, query url.Values, args map[string]interface{}) error {
	rc, err := buildContext(args)
	if err != nil {
		exitOverride = emitCommandError(os.Stdout, os.Stderr, command, err, effectiveFormat())
		return errSeeEnvelope()
	}
	r, err := rc.client.Get(rc.ctx, path, query)
	if err != nil {
		exitOverride = emitCommandError(os.Stdout, os.Stderr, command, err, rc.format)
		return errSeeEnvelope()
	}
	return rc.renderSuccess(command, rawOrNil(r.Data), rawOrNil(r.Pagination))
}

// fetchList issues a GET that auto-paginates unless --no-paginate or a
// non-zero --page disables it, then renders the merged success envelope.
// Used by the paginated list commands (experiments/gates/metrics/segments).
func fetchList(command, path string, query url.Values, args map[string]interface{}) error {
	rc, err := buildContext(args)
	if err != nil {
		exitOverride = emitCommandError(os.Stdout, os.Stderr, command, err, effectiveFormat())
		return errSeeEnvelope()
	}
	r, err := getPaged(rc, path, query)
	if err != nil {
		exitOverride = emitCommandError(os.Stdout, os.Stderr, command, err, rc.format)
		return errSeeEnvelope()
	}
	return rc.renderSuccess(command, rawOrNil(r.Data), rawOrNil(r.Pagination))
}

// getPaged honours the pagination-disabling flags (--no-paginate / --page)
// per the spec's pagination-semantics pattern, falling back to GetAll for
// the auto-follow case.
func getPaged(rc *runContext, path string, query url.Values) (*client.Response, error) {
	if flags.NoPaginate || flags.Page > 0 {
		return rc.client.Get(rc.ctx, path, query)
	}
	return rc.client.GetAll(rc.ctx, path, query)
}

// dataOrEmptyArray returns the raw data, or an empty JSON array when the
// payload is absent — used by aggregation commands that always present an
// array even on a missing section.
func dataOrEmptyArray(r json.RawMessage) interface{} {
	if len(r) == 0 {
		return json.RawMessage("[]")
	}
	return r
}
