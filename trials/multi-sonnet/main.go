package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const version = "0.1.0"

// Exit codes per spec.
const (
	exitSuccess   = 0
	exitOperation = 1
	exitUsage     = 2
	exitAuth      = 3
)

// globalFlags holds the three flags that may appear anywhere on the command line.
type globalFlags struct {
	base    string
	token   string
	timeout time.Duration
}

// extractFlags scans args for --base, --token, --timeout (in --flag value or
// --flag=value forms) and returns the resolved flags plus the remaining
// positional arguments (the subcommand and its args).  Any unrecognised flag
// (i.e. a "--something" that is not one of the three) is a usage error and
// causes the function to return a non-nil error.
func extractFlags(args []string) (globalFlags, []string, error) {
	gf := globalFlags{timeout: 5 * time.Second}
	var positional []string

	i := 0
	for i < len(args) {
		arg := args[i]

		if !strings.HasPrefix(arg, "-") {
			// Plain positional argument.
			positional = append(positional, arg)
			i++
			continue
		}

		// Strip leading dashes (accept both -flag and --flag).
		name := strings.TrimLeft(arg, "-")

		// May carry an inline value: --flag=value.
		var inlineValue string
		hasInline := false
		if idx := strings.IndexByte(name, '='); idx >= 0 {
			inlineValue = name[idx+1:]
			name = name[:idx]
			hasInline = true
		}

		// Only the three recognised flags are allowed; anything else is an error.
		if name != "base" && name != "token" && name != "timeout" {
			return gf, nil, fmt.Errorf("unknown flag: --%s", name)
		}

		// Consume the value: either already inline, or the next arg.
		var value string
		if hasInline {
			value = inlineValue
			i++
		} else {
			i++
			if i >= len(args) {
				return gf, nil, fmt.Errorf("flag needs an argument: --%s", name)
			}
			value = args[i]
			i++
		}

		switch name {
		case "base":
			gf.base = value
		case "token":
			gf.token = value
		case "timeout":
			d, err := time.ParseDuration(value)
			if err != nil {
				return gf, nil, fmt.Errorf("invalid --timeout value %q: %w", value, err)
			}
			gf.timeout = d
		}
	}

	return gf, positional, nil
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	gf, positional, err := extractFlags(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitUsage
	}

	if len(positional) == 0 {
		fmt.Fprintln(os.Stderr, "error: no command given (try: version, inspect)")
		return exitUsage
	}

	cmd := positional[0]
	cmdArgs := positional[1:]

	switch cmd {
	case "version":
		return cmdVersion()
	case "inspect":
		return cmdInspect(cmdArgs, gf)
	default:
		fmt.Fprintf(os.Stderr, "error: unknown command %q\n", cmd)
		return exitUsage
	}
}

func cmdVersion() int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]string{"name": "multi", "version": version})
	return exitSuccess
}

func cmdInspect(args []string, gf globalFlags) int {
	// args at this point are the non-flag positional arguments after the
	// subcommand.  There must be exactly one: the id.
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "error: inspect requires an id argument")
		return exitUsage
	}
	id := args[0]

	// Resolve base URL.
	baseURL := gf.base
	if baseURL == "" {
		baseURL = os.Getenv("MULTI_BASE_URL")
	}
	if baseURL == "" {
		fmt.Fprintln(os.Stderr, "error: missing base URL (use --base or MULTI_BASE_URL)")
		return exitUsage
	}

	// Resolve token — required before any request.
	token := gf.token
	if token == "" {
		token = os.Getenv("MULTI_TOKEN")
	}
	if token == "" {
		fmt.Fprintln(os.Stderr, "error: authentication required (use --token or MULTI_TOKEN)")
		return exitAuth
	}

	// Fan out concurrently with a shared timeout context.
	ctx, cancel := context.WithTimeout(context.Background(), gf.timeout)
	defer cancel()

	type result struct {
		key  string
		data json.RawMessage
		// code semantics:
		//   401  → auth failure
		//   0    → timeout (context deadline exceeded, no response)
		//   any other → use data as-is (may be null for 5xx or transport error)
		code int
	}

	slots := []string{"a", "b", "c"}
	resultCh := make(chan result, len(slots))

	var wg sync.WaitGroup
	client := &http.Client{}

	for _, slot := range slots {
		slot := slot // capture
		wg.Add(1)
		go func() {
			defer wg.Done()
			url := fmt.Sprintf("%s/%s/%s", baseURL, slot, id)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				// Request construction error — treat as context/transport failure.
				resultCh <- result{key: slot, code: 0}
				return
			}
			// Bearer token: set on the request, never written to stdout/stderr.
			req.Header.Set("Authorization", "Bearer "+token)

			resp, err := client.Do(req)
			if err != nil {
				// Distinguish between a context deadline and a plain transport error.
				if ctx.Err() != nil {
					// Deadline exceeded — fatal per spec.
					resultCh <- result{key: slot, code: 0}
				} else {
					// Unreachable within deadline — tolerated partial failure → null.
					resultCh <- result{key: slot, data: nullJSON(), code: 599}
				}
				return
			}
			defer resp.Body.Close()

			body, _ := io.ReadAll(resp.Body)

			switch {
			case resp.StatusCode == http.StatusUnauthorized:
				resultCh <- result{key: slot, code: 401}
			case resp.StatusCode >= 500:
				// 5xx: tolerated partial failure → null.
				resultCh <- result{key: slot, data: nullJSON(), code: resp.StatusCode}
			default:
				// 2xx (or anything else) — use the body as JSON; null on parse failure.
				var raw json.RawMessage
				if err := json.Unmarshal(body, &raw); err != nil {
					raw = nullJSON()
				}
				resultCh <- result{key: slot, data: raw, code: resp.StatusCode}
			}
		}()
	}

	// Close the channel once all goroutines finish.
	go func() {
		wg.Wait()
		close(resultCh)
	}()

	// Collect results.
	merged := make(map[string]json.RawMessage, len(slots))
	timedOut := false
	authFailed := false

	for r := range resultCh {
		switch {
		case r.code == 401:
			authFailed = true
		case r.code == 0:
			// code==0 means the goroutine detected a context deadline (or a
			// request-construction error, which we also treat as fatal).
			timedOut = true
		default:
			merged[r.key] = r.data
		}
	}

	if authFailed {
		fmt.Fprintln(os.Stderr, "error: authentication failure (upstream 401)")
		return exitAuth
	}
	if timedOut {
		fmt.Fprintln(os.Stderr, "error: operation timed out")
		return exitOperation
	}

	// Emit merged JSON: ensure every slot is present (fill gaps with null).
	out := make(map[string]json.RawMessage, len(slots))
	for _, k := range slots {
		if v, ok := merged[k]; ok {
			out[k] = v
		} else {
			out[k] = nullJSON()
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, "error: encoding output:", err)
		return exitOperation
	}
	return exitSuccess
}

func nullJSON() json.RawMessage {
	return json.RawMessage("null")
}
