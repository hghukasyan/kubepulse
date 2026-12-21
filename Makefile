GO ?= go
BIN ?= bin
VERSION ?= 0.1.0-preview
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: all build test race bench lint fmt tidy integration e2e docscheck website

all: test build

build:
	mkdir -p $(BIN)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/kubepulse ./cmd/kubepulse
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/kubepulse-agent ./cmd/agent

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

bench:
	$(GO) test -bench=. -benchmem -count=5 ./benchmarks

lint:
	golangci-lint run ./...
	@golangci-lint version | grep -q '2.16' || echo "warning: pin golangci-lint v2.16.0 for Go 1.27"

helm:
	helm lint deploy/helm/kubepulse
	helm template kubepulse deploy/helm/kubepulse >/dev/null

fmt:
	$(GO) fmt ./...

tidy:
	$(GO) mod tidy

# Integration tests require an explicitly authorized disposable kubeconfig.
# A context name beginning with kind- is not sufficient.
integration:
	$(GO) test ./tests/integration -count=1

e2e:
	bash scripts/kind-disposable.sh

docscheck:
	python3 scripts/check-docs.py

website:
	python3 scripts/check-website.py
