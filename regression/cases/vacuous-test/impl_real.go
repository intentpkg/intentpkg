//go:build !stub

package calc

// Add returns the sum of a and b — the real implementation, selected when the
// `stub` build tag is absent (normal `go test`).
func Add(a, b int) int { return a + b }
