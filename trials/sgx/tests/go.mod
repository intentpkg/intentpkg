// Nested module so the root `intentpkg` module's `go test ./...` does not sweep
// in these standalone sgx describe-stage test files (the runnable sgx suite is
// the separate module at trials/sgx/src/). This dir also holds the sgx ledger
// (intent-map.yaml) that `intentpkg check trials/sgx` reads.
module sgxtest

go 1.25
