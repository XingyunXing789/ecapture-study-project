#!/usr/bin/env bash
# WSL2 Ubuntu bootstrap for ecapture-study-project (Phase 3+).
# Run inside the imported Ubuntu distro:  bash scripts/wsl-setup.sh
# Installs the eBPF toolchain and compiles the embedded BPF objects.
set -euo pipefail

# Work from the repository root regardless of the caller's directory.
cd "$(dirname "$0")/.."

echo "[1/4] apt sources -> huaweicloud mirror"
sed -i 's|http://archive.ubuntu.com|https://mirrors.huaweicloud.com|g; s|http://security.ubuntu.com|https://mirrors.huaweicloud.com|g' /etc/apt/sources.list || true

# eBPF tracepoint attach needs tracefs mounted (minimal rootfs images skip it)
mountpoint -q /sys/kernel/tracing || mount -t tracefs tracefs /sys/kernel/tracing

echo "[2/4] installing toolchain"
apt-get update
# bpftool is a virtual package on 22.04; provided by kernel tools-common packages
apt-get install -y clang llvm libbpf-dev linux-hwe-6.5-tools-common gcc-multilib

echo "[3/4] generating vmlinux.h and compiling eBPF objects"
bash scripts/build-bpf.sh

echo "[4/4] done"
echo "next: go build (GOOS=linux) and run 'sudo ./ecapture-study hello'"
