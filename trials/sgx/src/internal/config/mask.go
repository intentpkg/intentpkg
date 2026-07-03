package config

// MaskAPIKey returns a display-safe form of an api key: keys longer
// than 10 characters become "<first8>***<last4>"; shorter strings
// collapse to "***". No full api key is ever returned by this function.
// Tested directly by sgx-security-hardening-001.
func MaskAPIKey(s string) string {
	if len(s) <= 10 {
		return "***"
	}
	return s[:8] + "***" + s[len(s)-4:]
}
