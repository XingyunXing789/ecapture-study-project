#!/usr/bin/env bash
# Compile the eBPF C programs into the objects embedded by the Go probes.
# Requires: clang, llvm, libbpf-dev, bpftool (see scripts/wsl-setup.sh).
# Run from the repository root:  bash scripts/build-bpf.sh
set -euo pipefail

cd "$(dirname "$0")/.."

BPFTOOL="${BPFTOOL:-}"
if [ -z "${BPFTOOL}" ]; then
    # The /usr/sbin/bpftool wrapper rejects WSL2 kernel versions, so pick the
    # highest versioned binary directly when one exists.
    BPFTOOL="$(find /usr/lib -name 'bpftool' -type f 2>/dev/null | sort -V | tail -1)"
fi
if [ -z "${BPFTOOL}" ]; then
    BPFTOOL="$(command -v bpftool || true)"
fi
if [ -z "${BPFTOOL}" ]; then
    echo "error: bpftool not found (apt-get install linux-tools-common)" >&2
    exit 1
fi

if [ ! -f kern/vmlinux.h ]; then
    echo "[bpf] generating kern/vmlinux.h"
    "${BPFTOOL}" btf dump file /sys/kernel/btf/vmlinux format c > kern/vmlinux.h
fi

build() {
    local src="$1" out="$2"
    echo "[bpf] ${src} -> ${out}"
    clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I kern -c "kern/${src}" -o "${out}"
}

build hello_kern.c internal/probe/hello/hello_bpf.o
build bash_kern.c  internal/probe/bash/bash_bpf.o
build zsh_kern.c   internal/probe/zsh/zsh_bpf.o
build tls_kern.c   internal/probe/tls/tls_bpf.o
build redis_kern.c internal/probe/redis/redis_bpf.o
build mysql_kern.c internal/probe/mysql/mysql_bpf.o

echo "[bpf] done"
