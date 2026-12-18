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

.PHONY: linux linux-amd64 linux-arm64
linux: linux-amd64 linux-arm64

linux-amd64 linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(@:linux-%=%) $(GO) build -trimpath -o bin/agent-desk-$@ ./cmd/agent-desk

.PHONY: linux-dist
linux-dist: linux
	@set -e; for arch in amd64 arm64; do \
		name=agent-desk-linux-$$arch; \
		COPYFILE_DISABLE=1 tar -czf bin/$$name.tar.gz README.md .agents/plugins/marketplace.json plugins/agent-desk bin/$$name; \
	done
	cd bin && shasum -a 256 agent-desk-linux-*.tar.gz > SHA256SUMS
