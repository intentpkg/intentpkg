package main

import (
	"context"
	"errors"
	"os"

	"example.com/sgx/internal/api"
	"example.com/sgx/internal/client"
	"example.com/sgx/internal/config"
	"example.com/sgx/internal/output"
)

// runContext bundles the resolved settings + the HTTP client + the
// effective output format so subcommand handlers don't have to repeat
// the wiring boilerplate. Built once per command invocation.
type runContext struct {
	ctx      context.Context
	resolved config.Resolved
	client   *client.Client
	format   output.Format
	args     map[string]interface{}
}

// buildContext loads the config, resolves all chains, validates the
// resulting api key (returning an *api.APIError on missing creds so the
// exit code maps to 2 per spec), and constructs the HTTP client.
//
// callerArgs lets the command annotate the envelope's `args` field with
// whatever it wants the consumer to see (positional ids, key flag
// values, etc.). The caller controls the shape; we don't add anything.
func buildContext(callerArgs map[string]interface{}) (*runContext, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	res := config.Resolve(cfg, flags.APIKey, flags.BaseURL, flags.Format, flags.Project)

	formatStr := res.Format
	if formatStr == "" {
		formatStr = config.DefaultFormat
	}
	if !output.ValidFormat(formatStr) {
		return nil, errors.New("invalid format")
	}
	format := output.Format(formatStr)

	if res.APIKey == "" {
		return nil, api.NewAuthError("no api key configured")
	}

	httpCli := client.New(res.BaseURL, res.APIKey, flags.Verbose, os.Stderr)
	return &runContext{
		ctx:      context.Background(),
		resolved: res,
		client:   httpCli,
		format:   format,
		args:     callerArgs,
	}, nil
}

// renderSuccess writes a SuccessEnvelope built from the response Data /
// Pagination. Data is passed through verbatim — it's already JSON.
func (rc *runContext) renderSuccess(command string, data interface{}, pagination interface{}) error {
	return output.EmitSuccess(os.Stdout, command, rc.args, data, pagination, rc.format)
}

// effectiveFormat returns the format the caller should use even when
// buildContext failed (e.g. credential resolution error) — we still
// want to render the error envelope in the right format.
func effectiveFormat() output.Format {
	if flags.Format != "" && output.ValidFormat(flags.Format) {
		return output.Format(flags.Format)
	}
	if envFmt := os.Getenv("SGX_FORMAT"); envFmt != "" && output.ValidFormat(envFmt) {
		return output.Format(envFmt)
	}
	return output.FormatJSON
}
