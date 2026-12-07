#!/usr/bin/env bash
# WSL2 Ubuntu bootstrap for ecapture-study-project (Phase 3+).
# Run inside the imported Ubuntu distro:  bash scripts/wsl-setup.sh
# Installs the eBPF toolchain and compiles the embedded BPF objects.
set -euo pipefail

echo "[1/4] apt sources -> huaweicloud mirror"
sed -i 's|http://archive.ubuntu.com|https://mirrors.huaweicloud.com|g; s|http://security.ubuntu.com|https://mirrors.huaweicloud.com|g' /etc/apt/sources.list || true

# eBPF tracepoint attach needs tracefs mounted (minimal rootfs images skip it)
mountpoint -q /sys/kernel/tracing || mount -t tracefs tracefs /sys/kernel/tracing

echo "[2/4] installing toolchain"
apt-get update
# bpftool is a virtual package on 22.04; provided by kernel tools-common packages
apt-get install -y clang llvm libbpf-dev linux-hwe-6.5-tools-common gcc-multilib

echo "[3/4] generating vmlinux.h"
BPF_HEADERS_DIR="$(mktemp -d)"
# Call the versioned binary directly: the /usr/sbin/bpftool wrapper rejects
# WSL2 kernel versions (no matching linux-tools-$(uname -r) package exists).
BPFTOOL="$(find /usr/lib -name 'bpftool' -type f 2>/dev/null | sort -V | tail -1)"
echo "using bpftool: ${BPFTOOL}"
"${BPFTOOL}" btf dump file /sys/kernel/btf/vmlinux format c > "${BPF_HEADERS_DIR}/vmlinux.h"
cp "${BPF_HEADERS_DIR}/vmlinux.h" kern/vmlinux.h

echo "[4/4] compiling eBPF objects"
cd kern
clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I. -c hello_kern.c -o ../internal/probe/hello/hello_bpf.o
clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I. -c bash_kern.c -o ../internal/probe/bash/bash_bpf.o
clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I. -c tls_kern.c -o ../internal/probe/tls/tls_bpf.o
clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I. -c redis_kern.c -o ../internal/probe/redis/redis_bpf.o
cd ..
echo "done: hello_bpf.o, bash_bpf.o, tls_bpf.o, redis_bpf.o"
echo "next: go build (GOOS=linux) and run 'sudo ./ecapture-study hello'"
