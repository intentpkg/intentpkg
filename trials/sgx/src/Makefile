.PHONY: build install test release

VERSION ?= 0.1.0-trial
LDFLAGS := -X example.com/sgx/internal/version.Version=$(VERSION)

build:
	go build -ldflags "$(LDFLAGS)" -o sgx ./cmd/sgx

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/sgx

test:
	go test ./...

release:
	goreleaser release --clean
