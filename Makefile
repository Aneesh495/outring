GO ?= go
SOURCE := $(shell git rev-parse HEAD 2>/dev/null || echo working-tree)
VERSION ?= dev

.PHONY: bootstrap build test serve demo acceptance verify
bootstrap: build
build:
	$(GO) build -trimpath -ldflags "-X main.source=$(SOURCE) -X main.version=$(VERSION)" -o bin/outring ./cmd/outring
test:
	$(GO) test ./...
serve: build
	./bin/outring serve
demo: build
	./bin/outring demo
acceptance: build
	./bin/outring acceptance
verify: build
	./bin/outring verify run/demo.replay.json
