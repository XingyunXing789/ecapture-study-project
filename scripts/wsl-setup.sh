#!/usr/bin/env bash
# WSL2 Ubuntu bootstrap for ecapture-study-project (Phase 3+).
# Run inside the imported Ubuntu distro:  bash scripts/wsl-setup.sh
# Installs the eBPF toolchain and compiles the embedded BPF objects.
set -euo pipefail

echo "[1/4] apt sources -> huaweicloud mirror"
sed -i 's|http://archive.ubuntu.com|https://mirrors.huaweicloud.com|g; s|http://security.ubuntu.com|https://mirrors.huaweicloud.com|g' /etc/apt/sources.list || true

echo "[2/4] installing toolchain"
apt-get update
apt-get install -y clang llvm libbpf-dev bpftool gcc-multilib

echo "[3/4] generating vmlinux.h"
BPF_HEADERS_DIR="$(mktemp -d)"
bpftool btf dump file /sys/kernel/btf/vmlinux format c > "${BPF_HEADERS_DIR}/vmlinux.h"
cp "${BPF_HEADERS_DIR}/vmlinux.h" kern/vmlinux.h

echo "[4/4] compiling eBPF objects"
cd kern
clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -I. -c hello_kern.c -o ../internal/probe/hello/hello_bpf.o
cd ..
echo "done: internal/probe/hello/hello_bpf.o"
echo "next: go build (GOOS=linux) and run 'sudo ./ecapture-study hello'"
