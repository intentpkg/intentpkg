package main

import "os"

// main is the binary entry point. cobra's Execute() returns an error
// when arg parsing fails or a RunE returned an error that escaped the
// emitCommandError flow; in either case we exit non-zero. The exit-code
// mapping for runtime API errors is set by emitCommandError, which sets
// `exitOverride` for the resolver in root.go's Execute to pick up.
func main() {
	os.Exit(Execute())
}
