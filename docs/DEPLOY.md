# Deployment Guide (minimal)

This is a **non-commercial study tool**. This guide covers the smallest
correct way to run it on a Linux host; it is not a production playbook.

## What the tool is

`ecapture-study` is a single static Linux binary that attaches eBPF
programs (ringbuf-based) to capture TLS keys / plaintext events of
selected processes and prints them as text, JSON, CSV or pcapng.

## Prerequisites

- Linux kernel with BTF (`/sys/kernel/btf/vmlinux` exists) and ringbuf
  support (kernel >= 5.8).
- Root or a user with `CAP_BPF`, `CAP_PERFMON` and (for tracepoints)
  `CAP_SYS_ADMIN`-class privileges. The simplest lab setup is
  `sudo` or `docker --privileged`.
- For building: Go 1.27+, clang/llvm, libbpf-dev, bpftool.

## Option A — build natively on Linux (or WSL2)

```bash
# 1. generate the kernel type header (once, and after kernel upgrades)
bpftool btf dump file /sys/kernel/btf/vmlinux format c > kern/vmlinux.h

# 2. compile eBPF objects (not committed to the repository)
make bpf

# 3. build static Linux binaries
make release          # -> bin/ecapture-study-linux-amd64 / -arm64

sudo ./bin/ecapture-study-linux-amd64 bash     # example probe
sudo ./bin/ecapture-study-linux-amd64 --config ecapture.yaml tls
```

## Option B — Docker

```bash
# On a Linux host, generate kern/vmlinux.h first (see the Dockerfile
# header comment): a container build cannot read host kernel BTF.
bpftool btf dump file /sys/kernel/btf/vmlinux format c > kern/vmlinux.h

docker build -t ecapture-study:local .

# Run against the host's processes (--pid=host) with BPF privileges:
docker run --rm --privileged --pid=host \
  -v "$PWD/ecapture.yaml:/etc/ecapture.yaml:ro" \
  ecapture-study:local --config /etc/ecapture.yaml bash

# Mock probe needs no privileges (useful for smoke tests in CI):
docker run --rm ecapture-study:local --dry-run
```

## Configuration

All knobs come from a YAML file or CLI flags (flags win). Never bake
machine-specific paths or credentials into images; mount the config
file read-only instead, as shown above. See `ecapture.example.yaml`
for every key. `--debug` additionally prints normalized config and
pipeline diagnostics to stderr.

## Data directory and backups

The tool is stateless by itself; the only data it produces is the
event output. Two things are worth treating as records:

- `output-file` (if set): every captured event is appended here in
  addition to stdout. This file is the audit trail — back it up with
  ordinary file copies or log shipping; there is no internal rotation,
  so size it or rotate externally.
- `ecapture.yaml`: version-control it or back it up with your
  infrastructure config so captures stay reproducible.

Nothing else is written to disk (no caches, no databases), so backups
reduce to "keep the config and the output files".

## Boundaries

- This is source-available, **non-commercial** software (PolyForm
  Noncommercial 1.0.0); see README §License.
- Not hardened for hostile multi-tenant environments; the process
  filter is a convenience, not a security boundary.
- Any commercial version would be developed in a separate private
  repository, not in this public one.
