// Package version exposes the build-time version string and runtime
// metadata used by the `sgx version` command.
package version

import "runtime"

// Version is set at link time via -ldflags
// (-X example.com/sgx/internal/version.Version=<value>).
// An untagged dev build leaves it at the placeholder below.
var Version = "0.0.0-dev"

// Info is the payload `sgx version` wraps in the SuccessEnvelope.
type Info struct {
	Version   string `json:"version"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Current returns the build / runtime info for this binary.
func Current() Info {
	return Info{
		Version:   Version,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}
