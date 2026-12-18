GO ?= go

.PHONY: build check test
build:
	$(GO) build -o bin/agent-desk ./cmd/agent-desk

test:
	$(GO) test -vet=off ./...

check:
	test -z "$$(gofmt -l cmd internal)"
	$(GO) vet ./...
	golangci-lint run ./...
	$(MAKE) test
