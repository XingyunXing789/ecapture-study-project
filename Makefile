# ecapture-study-project build tooling.
#
#   make bpf          compile the eBPF C programs (Linux only; needs clang)
#   make build        build the binary for the host platform
#   make linux        cross-compile a Linux amd64 binary into bin/
#   make test         run all tests
#   make fmt vet      format / static checks
#   make release      linux/amd64 + linux/arm64 binaries into bin/
#   make clean        remove build outputs
#
# On Windows use scripts/build-linux.ps1 instead of `make linux`.

BINARY      := ecapture-study
PKG         := ./...
BIN_DIR     := bin
GO          ?= go
GOFLAGS     ?=

.PHONY: all build linux release test fmt vet bpf clean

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

clean:
	$(GO) clean
	rm -rf $(BIN_DIR) $(BINARY)
