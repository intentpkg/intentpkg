package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const version = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: multi <command> [args]\n")
		os.Exit(2)
	}

	cmd := os.Args[1]

	switch cmd {
	case "version":
		handleVersion()
	case "inspect":
		handleInspect(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		os.Exit(2)
	}
}

func handleVersion() {
	output := map[string]string{
		"name":    "multi",
		"version": version,
	}
	json.NewEncoder(os.Stdout).Encode(output)
	os.Exit(0)
}

func handleInspect(args []string) {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fs.Usage = func() {}

	baseURL := fs.String("base", "", "base URL for upstream endpoints")
	token := fs.String("token", "", "bearer token for authentication")
	timeoutStr := fs.String("timeout", "5s", "operation timeout")

	err := fs.Parse(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "usage: multi inspect [--base URL] [--token TOKEN] [--timeout DURATION] ID\n")
		os.Exit(2)
	}

	// Check for the id argument
	positionalArgs := fs.Args()
	if len(positionalArgs) == 0 {
		fmt.Fprintf(os.Stderr, "usage: multi inspect [--base URL] [--token TOKEN] [--timeout DURATION] ID\n")
		os.Exit(2)
	}
	id := positionalArgs[0]

	// Resolve baseURL from flag or env
	if *baseURL == "" {
		*baseURL = os.Getenv("MULTI_BASE_URL")
	}
	if *baseURL == "" {
		fmt.Fprintf(os.Stderr, "error: --base flag or MULTI_BASE_URL env var is required\n")
		os.Exit(2)
	}

	// Resolve token from flag or env
	if *token == "" {
		*token = os.Getenv("MULTI_TOKEN")
	}
	if *token == "" {
		fmt.Fprintf(os.Stderr, "error: authentication required (--token flag or MULTI_TOKEN env var)\n")
		os.Exit(3)
	}

	// Parse timeout
	timeout, err := time.ParseDuration(*timeoutStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid timeout duration: %v\n", err)
		os.Exit(2)
	}

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Fan out to three endpoints in parallel
	results := fetchConcurrent(ctx, *baseURL, id, *token)

	// Check for timeout
	if ctx.Err() == context.DeadlineExceeded {
		fmt.Fprintf(os.Stderr, "error: operation timeout\n")
		os.Exit(1)
	}

	// Check for auth failures
	if results.AuthFailure {
		fmt.Fprintf(os.Stderr, "error: authentication failure\n")
		os.Exit(3)
	}

	// Output merged result
	output := map[string]interface{}{
		"a": results.A,
		"b": results.B,
		"c": results.C,
	}
	json.NewEncoder(os.Stdout).Encode(output)
	os.Exit(0)
}

type FetchResult struct {
	A           interface{}
	B           interface{}
	C           interface{}
	AuthFailure bool
}

func fetchConcurrent(ctx context.Context, baseURL string, id string, token string) FetchResult {
	result := FetchResult{}

	// Channels to collect results
	type endpointResult struct {
		endpoint string
		data     interface{}
		err      error
		status   int
	}

	ch := make(chan endpointResult, 3)

	// Fetch from endpoint A
	go func() {
		data, status, err := fetchEndpoint(ctx, baseURL+"/a/"+id, token)
		ch <- endpointResult{endpoint: "a", data: data, err: err, status: status}
	}()

	// Fetch from endpoint B
	go func() {
		data, status, err := fetchEndpoint(ctx, baseURL+"/b/"+id, token)
		ch <- endpointResult{endpoint: "b", data: data, err: err, status: status}
	}()

	// Fetch from endpoint C
	go func() {
		data, status, err := fetchEndpoint(ctx, baseURL+"/c/"+id, token)
		ch <- endpointResult{endpoint: "c", data: data, err: err, status: status}
	}()

	// Collect results
	for i := 0; i < 3; i++ {
		res := <-ch

		// Check for timeout
		if ctx.Err() == context.DeadlineExceeded {
			return result
		}

		// Handle auth failure
		if res.status == 401 {
			result.AuthFailure = true
			return result
		}

		// For 5xx or other errors, set slot to null
		if res.err != nil || res.status >= 500 {
			switch res.endpoint {
			case "a":
				result.A = nil
			case "b":
				result.B = nil
			case "c":
				result.C = nil
			}
		} else {
			// Success: unmarshal the JSON
			var data interface{}
			bodyBytes := res.data.([]byte)
			if err := json.Unmarshal(bodyBytes, &data); err != nil {
				switch res.endpoint {
				case "a":
					result.A = nil
				case "b":
					result.B = nil
				case "c":
					result.C = nil
				}
			} else {
				switch res.endpoint {
				case "a":
					result.A = data
				case "b":
					result.B = data
				case "c":
					result.C = data
				}
			}
		}
	}

	return result
}

func fetchEndpoint(ctx context.Context, url string, token string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}

	return body, resp.StatusCode, nil
}
