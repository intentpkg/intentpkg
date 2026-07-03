package client

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// MaxPages caps the number of pages auto-pagination will follow before
// stopping. Spec's "hard cap of 20 pages".
const MaxPages = 20

// pagination is the parsed shape of the `pagination` field on each
// paginated response.
type pagination struct {
	NextPage string `json:"nextPage"`
}

// GetAll follows nextPage URLs starting from path?query, up to MaxPages.
// The returned Response carries:
//   - Data: a merged JSON array of all per-page Data slices
//   - Pagination: the last page's pagination object (so consumers can
//     see whether nextPage was nil at termination)
//
// When the per-page Data is not a JSON array, GetAll falls back to
// returning just the first page (single-call semantics). That matches
// spec endpoints like `metrics/sources` whose responses are objects.
func (c *Client) GetAll(ctx context.Context, path string, query url.Values) (*Response, error) {
	first, err := c.Get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	if !isJSONArray(first.Data) {
		return first, nil
	}
	var merged []json.RawMessage
	if err := json.Unmarshal(first.Data, &merged); err != nil {
		return first, nil
	}
	lastPagination := first.Pagination
	next := extractNextPage(first.Pagination)
	pageCount := 1
	for next != "" && pageCount < MaxPages {
		pageCount++
		nextPath, nextQuery := splitURL(next)
		page, err := c.Get(ctx, nextPath, nextQuery)
		if err != nil {
			return nil, err
		}
		if !isJSONArray(page.Data) {
			break
		}
		var pageRows []json.RawMessage
		if err := json.Unmarshal(page.Data, &pageRows); err != nil {
			break
		}
		merged = append(merged, pageRows...)
		lastPagination = page.Pagination
		next = extractNextPage(page.Pagination)
	}
	mergedBytes, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	return &Response{
		Data:       mergedBytes,
		Pagination: lastPagination,
	}, nil
}

// isJSONArray peeks the first non-whitespace byte of a json.RawMessage
// to check whether it begins with '['.
func isJSONArray(r json.RawMessage) bool {
	for _, b := range r {
		if b == ' ' || b == '\n' || b == '\t' || b == '\r' {
			continue
		}
		return b == '['
	}
	return false
}

func extractNextPage(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var p pagination
	if err := json.Unmarshal(raw, &p); err != nil {
		return ""
	}
	return p.NextPage
}

// splitURL splits a full URL (or a path?query string) into its path and
// parsed query. Used so a `nextPage` returned by the API can be fed
// back through Get with the same base URL.
func splitURL(raw string) (string, url.Values) {
	// If the API returns just a path+query (no scheme/host), prepend a
	// dummy host so url.Parse handles it consistently.
	parseable := raw
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		parseable = "http://h" + raw
	}
	u, err := url.Parse(parseable)
	if err != nil {
		return raw, nil
	}
	return u.Path, u.Query()
}
