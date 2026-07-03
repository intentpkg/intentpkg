package main

import "testing"

// TestResolveVersion locks the version-resolution precedence: an -ldflags
// override wins; else a real module build tag; else the compiled-in fallback.
// A plain `go build` (build version "" or "(devel)") must report the fallback,
// never a stale hard-coded number.
func TestResolveVersion(t *testing.T) {
	cases := []struct {
		name    string
		ldflags string
		build   string
		buildOK bool
		want    string
	}{
		{"ldflags wins over everything", "v1.2.3", "v9.9.9", true, "v1.2.3"},
		{"ldflags wins with no build info", "v1.2.3", "", false, "v1.2.3"},
		{"real module tag used", "", "v0.5.1", true, "v0.5.1"},
		{"devel falls back", "", "(devel)", true, versionFallback},
		{"empty build version falls back", "", "", true, versionFallback},
		{"no build info falls back", "", "", false, versionFallback},
	}
	for _, c := range cases {
		if got := resolveVersion(c.ldflags, c.build, c.buildOK); got != c.want {
			t.Errorf("%s: resolveVersion(%q, %q, %v) = %q, want %q",
				c.name, c.ldflags, c.build, c.buildOK, got, c.want)
		}
	}
	// the fallback must not be the retired 0.1.0 stamp
	if versionFallback == "0.1.0" {
		t.Errorf("versionFallback is still the stale 0.1.0")
	}
}
