# ecapture-study-project — minimal deployment image.
#
# Multi-stage build:
#   builder: compiles the eBPF objects (make bpf) and the Linux binaries
#            (make release). Building eBPF objects needs clang/llvm, libbpf
#            headers and bpftool.
#   runtime: slim image with only the static binaries.
#
# IMPORTANT (see docs/DEPLOY.md): a container build cannot read the host
# kernel's BTF at /sys/kernel/btf/vmlinux, so kern/vmlinux.h must be
# generated on a Linux host (or WSL2) BEFORE `docker build`:
#
#   bpftool btf dump file /sys/kernel/btf/vmlinux format c > kern/vmlinux.h
#
# Running the tool needs elevated BPF capabilities and the host PID
# namespace, for example:
#
#   docker run --rm --privileged --pid=host \
#     -v "$PWD/ecapture.yaml:/etc/ecapture.yaml:ro" \
#     ecapture-study:<tag> --config /etc/ecapture.yaml bash

FROM golang:1.27-bookworm AS builder

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
       clang llvm libbpf-dev linux-tools-common \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY . .

# Fails fast with a clear message when kern/vmlinux.h is missing.
RUN test -f kern/vmlinux.h || { \
      echo "error: kern/vmlinux.h missing; generate it on a Linux host:"; \
      echo "  bpftool btf dump file /sys/kernel/btf/vmlinux format c > kern/vmlinux.h"; \
      exit 1; }
RUN make bpf && make release

FROM debian:bookworm-slim

# cilium/ebpf is pure Go: no libbpf runtime dependency, only the binary.
COPY --from=builder /src/bin/ecapture-study-linux-amd64 /usr/local/bin/ecapture-study
COPY ecapture.example.yaml /usr/share/ecapture/example.yaml

ENTRYPOINT ["ecapture-study"]
