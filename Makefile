# ecapture-study-project build tooling.
#
#   make bpf          compile the eBPF C programs (Linux only; needs clang)
#   make build        build the binary for the host platform
#   make linux        cross-compile a Linux amd64 binary into bin/
#   make test         run all tests
#   make fmt vet      format / static checks
#   make tools        install pinned lint + vulncheck tools into .tools/bin
#   make lint         run golangci-lint (same version as CI)
#   make vulncheck    run govulncheck (call-graph-aware Go vuln scan)
#   make release      linux/amd64 + linux/arm64 binaries into bin/
#   make clean        remove build outputs
#
# On Windows use scripts/build-linux.ps1 instead of `make linux`.

BINARY      := ecapture-study
PKG         := ./...
BIN_DIR     := bin
GO          ?= go
GOFLAGS     ?=
TOOLS_BIN   := $(CURDIR)/.tools/bin
LINT_VER    := v2.16.0
VULN_VER    := v1.11.0

.PHONY: all build linux release test fmt vet bpf clean tools lint vulncheck

all: build

build:
	$(GO) build $(GOFLAGS) -o $(BINARY) .

linux:
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -o $(BIN_DIR)/$(BINARY)-linux-amd64 .

release:
	@mkdir -p $(BIN_DIR)
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -trimpath -ldflags "-s -w" -o $(BIN_DIR)/$(BINARY)-linux-amd64 .
	GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) -trimpath -ldflags "-s -w" -o $(BIN_DIR)/$(BINARY)-linux-arm64 .

test:
	$(GO) test $(PKG) -count=1

fmt:
	$(GO) fmt $(PKG)

vet:
	$(GO) vet $(PKG)

# Required once after cloning (and after editing kern/*.c): the objects are
# not committed, so Linux builds fail until they are compiled.
bpf:
	bash scripts/build-bpf.sh

# Project-local, pinned tools: no global install, no PATH change.
# Rollback: rm -rf .tools
tools:
	@mkdir -p $(TOOLS_BIN)
	GOBIN=$(TOOLS_BIN) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VER)
	GOBIN=$(TOOLS_BIN) $(GO) install golang.org/x/vuln/cmd/govulncheck@$(VULN_VER)

lint:
	$(TOOLS_BIN)/golangci-lint run $(PKG)

vulncheck:
	$(TOOLS_BIN)/govulncheck $(PKG)

clean:
	$(GO) clean
	rm -rf $(BIN_DIR) $(BINARY)
