// Package client wraps the Statsig console API. It is read-only, GET-only,
// auth-via-header, with retries-and-jitter on 429/network failures and
// auto-pagination across the `nextPage` URL field.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/sgx/internal/api"
	"example.com/sgx/internal/output"
)

// APIVersion is the value of the STATSIG-API-VERSION header on every
// request. Pinned to the spec's `api.version` field; tests assert this
// literal in sgx-functional-086.
const APIVersion = "20240601"

// Client carries the per-invocation HTTP config.
type Client struct {
	HTTP    *http.Client
	BaseURL string
	APIKey  string
	Verbose bool
	Stderr  io.Writer
}

// New builds a Client with a 30s per-request timeout (the spec's
// `## api.timeout` value).
func New(baseURL, apiKey string, verbose bool, stderr io.Writer) *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Verbose: verbose,
		Stderr:  stderr,
	}
}

// Response is the parsed body shape used by every paginated endpoint:
// {data: ..., pagination: {nextPage, ...}}. data may be an array or an
// object; we keep it as json.RawMessage and let the caller decide.
type Response struct {
	Data       json.RawMessage `json:"data"`
	Pagination json.RawMessage `json:"pagination"`
}

// Get issues GET <base><path>?<query>. It injects the two STATSIG
// headers + Content-Type, applies retry+backoff on 429 / network errors,
// and returns the decoded body. On non-2xx the returned error is an
// *api.APIError so the cobra layer can read its ExitCode.
//
// path is taken literally — colons in metric ids (`::`) are NOT
// url-encoded. The query is appended verbatim.
func (c *Client) Get(ctx context.Context, path string, query url.Values) (*Response, error) {
	full := c.BaseURL + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	body, err := c.doWithRetry(ctx, "GET", full)
	if err != nil {
		return nil, err
	}
	var resp Response
	if len(body) == 0 {
		return &resp, nil
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		// Body wasn't envelope-shaped; surface the raw payload as data so
		// the caller still gets *something* useful for endpoints that
		// return a bare object instead of {data:...}.
		resp.Data = body
	}
	return &resp, nil
}

// doWithRetry runs the request and handles 429 / transport-error
// retries with exponential backoff + jitter.
func (c *Client) doWithRetry(ctx context.Context, method, urlStr string) ([]byte, error) {
	const maxAttempts = 4 // initial + 3 retries
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, urlStr, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("STATSIG-API-KEY", c.APIKey)
		req.Header.Set("STATSIG-API-VERSION", APIVersion)
		req.Header.Set("Content-Type", "application/json")

		if c.Verbose {
			output.EmitVerboseRequest(c.Stderr, method, urlStr)
		}
		start := time.Now()
		resp, err := c.HTTP.Do(req)
		elapsed := time.Since(start)
		if err != nil {
			lastErr = api.Wrap(err)
			if attempt < maxAttempts-1 {
				if c.Verbose {
					fmt.Fprintf(c.Stderr, "retry: network error on attempt %d: %v\n", attempt+1, err)
				}
				sleep(ctx, backoffWithJitter(attempt, 0))
				continue
			}
			return nil, lastErr
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if c.Verbose {
			output.EmitVerboseResponse(c.Stderr, resp.StatusCode, resp.Status, elapsed.String(), len(body))
		}

		if resp.StatusCode == 429 && attempt < maxAttempts-1 {
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			if c.Verbose {
				fmt.Fprintf(c.Stderr, "retry: 429 on attempt %d\n", attempt+1)
			}
			sleep(ctx, backoffWithJitter(attempt, retryAfter))
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return body, nil
		}
		return nil, classifyHTTP(resp.StatusCode, urlStr, body)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, api.NewServerError(0, "exhausted retries")
}

// classifyHTTP converts a non-2xx response into an *api.APIError with
// hint text per spec's `## patterns.error-hints` section.
func classifyHTTP(status int, urlStr string, body []byte) error {
	msg := extractMessage(body, status)
	switch status {
	case 401:
		return api.NewAuthError(msg)
	case 403:
		return api.NewForbiddenError(msg)
	case 404:
		hint := "the resource was not found"
		switch {
		case strings.Contains(urlStr, "/reports"):
			hint = "reports lag — try an older --date"
		case strings.Contains(urlStr, "/experiments/"):
			hint = "try `sgx experiments list` to see available experiment ids"
		}
		return api.NewNotFoundError(msg, hint)
	case 400:
		e := &api.APIError{StatusCode: 400, Message: msg}
		if strings.Contains(urlStr, "/pulse_results") {
			e.Hint = "try omitting --control / --test so sgx auto-resolves the groups"
		}
		return e
	case 429:
		return &api.APIError{
			StatusCode: 429,
			Message:    msg,
			Hint:       "rate-limited — reduce --concurrency or retry later",
		}
	default:
		return api.NewServerError(status, msg)
	}
}

func extractMessage(body []byte, status int) string {
	if len(body) == 0 {
		return fmt.Sprintf("HTTP %d", status)
	}
	var probe struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(body, &probe); err == nil {
		if probe.Message != "" {
			return probe.Message
		}
		if probe.Error != "" {
			return probe.Error
		}
	}
	return fmt.Sprintf("HTTP %d", status)
}
