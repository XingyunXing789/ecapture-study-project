# ecapture-study-project

[![CI](https://github.com/XingyunXing789/ecapture-study-project/actions/workflows/ci.yml/badge.svg)](https://github.com/XingyunXing789/ecapture-study-project/actions/workflows/ci.yml)

An independent study implementation of a modular eBPF event-capture framework
where probes feed a dispatcher and output pipeline, developed by studying the
public architecture and documentation of [gojue/ecapture](https://github.com/gojue/ecapture).

> **Independent implementation.** All code and documentation in this repository
> were written from scratch by the author by studying public architecture
> descriptions, papers and documentation. No upstream source code was copied.
> This is an unofficial project with no affiliation, endorsement, or
> sponsorship from gojue/ecapture, CFC4N, or its contributors. Original
> analysis documentation: [docs/index.html](docs/index.html).
>
> The `SEC("license")` declarations in `kern/*.c` are eBPF kernel requirements,
> not a license grant for this repository.

## Repositories

| Platform | Repository | Language | Notes |
|---|---|---|---|
| GitHub (English) | https://github.com/XingyunXing789/ecapture-study-project | English | this repository |
| Gitee (Chinese) | https://gitee.com/felix-luckdev/ecapture-study-project | Chinese | independently maintained Chinese edition, not a mirror |

The two repositories are maintained independently with separate commit
histories and pushed separately. Content is not automatically synced.

## Architecture

```
main.go → cli.Start() → cmd.Execute() (cobra)
                     └─► runtime.Runner.Run()   internal/runtime  (lifecycle only; no CLI knowledge)
                          ├─ factory.CreateProbe()   internal/factory  (registry, init()-self-registration)
                          ├─ probe.Initialize/Start  internal/probe/*  (one package per module)
                          │     └─ (eBPF: tracepoints/uprobes → ringbuf → decoded Events)
                          └─ dispatcher.Run()        internal/events   (context-aware, drains on shutdown)
                                └─ encoder → writers internal/output   (text | JSON | CSV | pcapng)
```

Dependency rule: every package points at `internal/domain`, and no package
imports a sibling sideways. Encoders that need plaintext framing (pcapng)
assert the typed `domain.StreamChunk` contract (`Payload`, `Direction`)
instead of reading probe-specific strings out of `Fields()`.

Key design (same as upstream): the framework only knows the `domain.Probe`
interface. Each module self-registers via `init()`, so **adding a probe requires
zero framework changes** — implement the interface, register, import.

Full map, diagrams, the executable dependency rules, and a step-by-step
"add a new probe" guide: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).
Design of the next milestone (real gotls probe):
[docs/gotls-design.md](docs/gotls-design.md).
Minimal deployment (native Linux and Docker, config mounting, output
backup notes): [docs/DEPLOY.md](docs/DEPLOY.md).

Visual diagrams (SVG, rendered on GitHub): [layers](docs/diagrams/layers.svg) ·
[self-registration](docs/diagrams/probe-registration.svg) ·
[run lifecycle](docs/diagrams/run-lifecycle.svg) ·
[data flow](docs/diagrams/dataflow.svg) ·
[CI quality gates](docs/diagrams/quality-gates.svg) ·
[config precedence](docs/diagrams/config-precedence.svg) ·
[re-entrant validation](docs/diagrams/validate-revalidate.svg) ·
[fail-loud contract](docs/diagrams/fail-loud.svg) ·
[registry order](docs/diagrams/registry-order.svg) ·
[runner boundary](docs/diagrams/runner-boundary.svg) ·
[audit lenses](docs/diagrams/audit-lenses.svg) ·
[silent error pipeline](docs/diagrams/silent-error-pipeline.svg) ·
[resource order](docs/diagrams/resource-order.svg) ·
[facade extraction](docs/diagrams/facade-extraction.svg) ·
[copy drift](docs/diagrams/copy-drift.svg) ·
[fitness rule update](docs/diagrams/fitness-rule-update.svg) ·
[dead cancel handle](docs/diagrams/dead-cancel-handle.svg) ·
[CSV schema freeze](docs/diagrams/csv-schema-freeze.svg) ·
[nil at the boundary](docs/diagrams/nil-at-the-boundary.svg) ·
[last copy retires](docs/diagrams/last-copy-retires.svg) ·
[share or standalone](docs/diagrams/share-or-standalone.svg) ·
[mock drift audit](docs/diagrams/mock-drift-audit.svg) ·
[stop handshake](docs/diagrams/stop-handshake.svg) ·
[close stops run](docs/diagrams/close-stops-run.svg) ·
[probe state machine](docs/diagrams/probe-state-machine.svg) ·
[mock generator seam](docs/diagrams/mock-generator-seam.svg) ·
[contract matrix](docs/diagrams/contract-matrix.svg) ·
[registry fail fast](docs/diagrams/registry-fail-fast.svg) ·
[error surfacing layers](docs/diagrams/error-surfacing-layers.svg) ·
[hello contract audit](docs/diagrams/hello-contract-audit.svg) ·
[hello joins facade](docs/diagrams/hello-joins-facade.svg) ·
[kernel stop handshake](docs/diagrams/kernel-stop-handshake.svg) ·
[contract matrix complete](docs/diagrams/contract-matrix-complete.svg) ·
[five probe audit](docs/diagrams/five-probe-audit.svg) ·
[parked reader trap](docs/diagrams/parked-reader-trap.svg) ·
[runstate promotion](docs/diagrams/runstate-promotion.svg) ·
[kernel stop sequence](docs/diagrams/kernel-stop-sequence.svg) ·
[rollback leak](docs/diagrams/rollback-leak.svg) ·
[one handshake six probes](docs/diagrams/one-handshake-six-probes.svg) ·
[dry-run binding audit](docs/diagrams/dry-run-binding-audit.svg) ·
[dry-run config seam](docs/diagrams/dry-run-config-seam.svg) ·
[single config source of truth](docs/diagrams/single-config-source-of-truth.svg) ·
[config precedence guard](docs/diagrams/config-precedence-guard.svg) ·
[dry-run filter audit](docs/diagrams/dry-run-filter-audit.svg) ·
[gotls filter seam](docs/diagrams/gotls-filter-seam.svg) ·
[process filter parity](docs/diagrams/process-filter-parity.svg) ·
[filter guard mutations](docs/diagrams/filter-guard-mutations.svg) ·
[pid truncation audit](docs/diagrams/pid-truncation-audit.svg) ·
[pid guard boundary](docs/diagrams/pid-guard-boundary.svg) ·
[hello silent flags](docs/diagrams/hello-silent-flags.svg) ·
[hello userspace filter](docs/diagrams/hello-userspace-filter.svg) ·
[filter surface parity](docs/diagrams/filter-surface-parity.svg) ·
[seam audit map](docs/diagrams/seam-audit-map.svg) ·
[knob audit](docs/diagrams/knob-audit.svg) ·
[debug pipeline tap](docs/diagrams/debug-pipeline-tap.svg) ·
[mock comm ruler](docs/diagrams/mock-comm-ruler.svg) ·
[comm parity chain](docs/diagrams/comm-parity-chain.svg) ·
[comm bytes vs chars](docs/diagrams/comm-bytes-vs-chars.svg) ·
[guard mutation matrix](docs/diagrams/guard-mutation-matrix.svg) ·
[close-ready audit](docs/diagrams/close-ready-audit.svg) ·
[ready close leak](docs/diagrams/ready-close-leak.svg) ·
[resource ownership pairs](docs/diagrams/resource-ownership-pairs.svg) ·
[close guard mutations](docs/diagrams/close-guard-mutations.svg).

## Phases

| Phase | Scope | Status |
|---|---|---|
| 1 | CLI skeleton (cobra entrance chain) | ✅ done |
| 2 | Framework core + mock bash probe (runs on Windows) | ✅ done |
| 3 | First real eBPF probe: `hello` (execve tracepoint) | ✅ done, verified in WSL2 |
| 4 | Real bash command capture (uretprobe on `readline`) | ✅ done, verified in WSL2 |
| 5 | TLS plaintext capture (uprobe on `SSL_write`) | ✅ done, verified in WSL2 |

Beyond the original plan:

| Improvement | Status |
|---|---|
| CSV encoder (`--output csv`) | ✅ |
| Regex event filter (`--filter`) | ✅ |
| Bidirectional TLS (`SSL_read` entry/exit map) | ✅ verified in WSL2 |
| `redis` probe (RESP decode, tracepoint on `read`) | ✅ verified in WSL2 |
| Exit statistics (`N events, M filtered out`) | ✅ |
| `--max-events N` auto-stop for scripts/CI | ✅ |
| Kernel-side `--pid` / `--comm` filtering (eBPF map, no ringbuf noise) | ✅ verified in WSL2 |
| Per-source statistics on exit (`top 3 sources`) | ✅ |
| GitHub Actions CI on Linux (build + vet + test) | ✅ |
| pcapng export for Wireshark (`--output pcapng`) | ✅ |
| `mysql` probe (MySQL wire protocol, COM_QUERY decoding) | ✅ verified in WSL2 |
| Repo hygiene: no binaries in Git, full `.gitignore` | ✅ |
| `zsh` probe (uretprobe on ZLE `zleentry`) | ✅ verified in WSL2 |
| Kernel-side `--pid`/`--comm` for bash + zsh too; mocks honor the same rule | ✅ verified in WSL2 |
| Compile-time `domain.Event` / `StreamChunk` assertions in every probe | ✅ |
| Build tooling: Makefile + `scripts/build-bpf.sh` | ✅ |
| CHANGELOG covering all milestones | ✅ |
| YAML config file (`-c`), flag > file > default precedence | ✅ |
| Architecture doc with diagrams ([docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)) | ✅ |
| Architecture conformance tests: module boundaries enforced in CI | ✅ |
| eBPF object ↔ Go contract test on Linux CI (C/Go name mismatch caught early) | ✅ |
| SVG architecture diagrams in `docs/diagrams/` (layers, self-registration, lifecycle, data flow, CI gates) | ✅ |
| Fail-loud config validation (negative `--max-events`, multi-document YAML, stale filter regexp) and embeddable `runtime.Runner` without a CLI | ✅ |
| Output-writer errors and probe Stop/Close errors returned (no silent data loss, non-zero exit on failure) | ✅ |
| Shared probe facade (`internal/probe/facade`): five copy-pasted lifecycles replaced by one implementation + five specs | ✅ |
| Facade owns cancellation: `Stop` and re-`Initialize` reach the Impl run context; `gotls` migrated onto the facade (six probes, one lifecycle) | ✅ |
| CSV encoder fails loudly on fields added after the header or reserved column names; dispatcher and every probe reject nil inputs at the boundary | ✅ |
| `facade.RunState`: hello's kernel exit handshake promoted to the shared facade; all six kernel probes (bash, zsh, tls, mysql, redis, hello) now have a synchronous `Stop` (unblocks parked `ringbuf.Read`), a closed `Events()` channel and a race-free `IsRunning` | ✅ |
| Single `CommonConfig` source of truth at the CLI boundary: `gotls --dry-run` shares `probeCfg.DryRun` so YAML `dry-run: true` works for every probe command, guarded by flag-binding and end-to-end tests | ✅ |
| Parameter seams guarded: `--pid` above `2^32-1` rejected in `config.Validate` (no silent u32 wrap); `hello` honors `--pid`/`--comm` through a userspace `peerFilter` using the same `facade.MatchProcess` rule as the mocks | ✅ |
| Config knobs audited: `--debug` finally has a consumer (`Runner` writes `[debug]` diagnostics to stderr); the `tls`/`gotls` mock comm fixtures fit the kernel's 15-byte `TASK_COMM_LEN`, so `--comm <mock comm>` selects the dry run's own process | ✅ |
| Facade teardown closes every acquisition: `Close` on an initialized but never-started probe now cancels the probe context created by `Initialize`, so no context or `AfterFunc` watch survives the probe | ✅ |

## Usage

Windows (mock mode, no eBPF):

```
go run . list
go run . bash --dry-run
go run . bash --dry-run --output json --output-file events.log
go run . gotls --dry-run
```

Linux (WSL2 supported; root required for eBPF):

```
sudo ./ecapture-study hello --output json     # every execve on the system
sudo ./ecapture-study bash --output json      # every interactive bash command
sudo ./ecapture-study zsh --output json       # every interactive zsh command
sudo ./ecapture-study tls --output json       # TLS plaintext, both directions
sudo ./ecapture-study redis --output json     # RESP commands from redis-server
sudo ./ecapture-study mysql --output json     # SQL queries from mysqld
```

Output formats: `--output text|json|csv|pcapng`, optional `--output-file events.log`,
`--filter "<regex>"` to keep only matching events, and `--max-events N` to stop
automatically. **Kernel-side** process filters `--pid N` / `--comm name` drop
unrelated events inside the eBPF programs, before they reach the ringbuf
(all uprobes; the mock probes apply the same rule so dry-run matches a real
capture). Every run ends with a one-line summary: `N events, M filtered out`.
Add `--debug` (or `debug: true` in the config file) to print `[debug]`
diagnostics to stderr: the normalized configuration, the encoder/writer
pipeline, and every event source with its count. Debug lines never touch
stdout or `--output-file`, so JSON/CSV/pcapng output stays parseable.

`pcapng` output is binary and opens in Wireshark; each captured TLS chunk
becomes one IPv4/TCP packet (link type DLT_RAW):

```
sudo ./ecapture-study tls --output pcapng --output-file tls.pcapng
```

## Configuration file

Any flag can come from a YAML file instead of the command line:

```
sudo ./ecapture-study tls -c ecapture.example.yaml
```

```yaml
output: json
output-file: events.log
filter: "GET|POST"
max-events: 100
pid: 4242
comm: curl
debug: false
dry-run: false
```

Precedence is **explicit flag > config file > default**. Only flags you did not
type are filled from the file, so `-c ecapture.example.yaml --output text` keeps
`text`. Unknown keys are rejected (`KnownFields(true)`) to catch typos early.
See [ecapture.example.yaml](ecapture.example.yaml) for a commented sample.

## Quality checks

Pinned local tools live in `.tools/bin` (gitignored — no global install and no
PATH change). Versions match CI exactly:

```
make tools      # install golangci-lint v2.16.0 + govulncheck v1.11.0
make lint       # same linter/version as CI (.golangci.yml)
make vulncheck  # call-graph-aware Go vulnerability scan
```

To remove them: `rm -rf .tools`. On Windows without `make`, invoke
`.tools/bin/golangci-lint.exe run ./...` and `.tools/bin/govulncheck.exe ./...`
directly. CI additionally runs `go test -race`, checks
vulnerabilities and validates the Dockerfile with `docker build`. The Go
toolchain version is pinned in `go.mod` and read by CI via `go-version-file`.

## Build

- Windows: `go build ./...` (the eBPF probes compile to stubs there)
- Linux: run `bash scripts/build-bpf.sh` once (needs clang/llvm/libbpf-dev,
  bpftool; inside WSL2 use `scripts/wsl-setup.sh`), then `make build`,
  cross-compile with `make linux`, both arches with `make release`
- Windows cross-compile helper: `powershell -File scripts/build-linux.ps1`
  (also needs the eBPF objects built once, in WSL2)
- The compiled objects are build artifacts and are not committed; CI compiles
  them from `kern/*.c` on every run

Make targets: `bpf`, `build`, `linux`, `release`, `test`, `fmt`, `vet`, `clean`.

## License

This repository is **source-available, non-commercial** software, licensed under
the [PolyForm Noncommercial License 1.0.0](LICENSE).

- You may read, study, modify and share the code for **non-commercial purposes**
  (personal learning, teaching, research, hobby projects).
- **Commercial use is not permitted** without a separate written commercial
  license from the author.
- This is not an OSI-approved open-source license; please describe it as
  "source-available, non-commercial", not "open source".

License history: the initial commits were published under the Apache License
2.0, and later commits briefly carried an "All rights reserved" notice. Those
historical commits remain under the terms they were published with; the
PolyForm Noncommercial License 1.0.0 applies to this version and all
subsequent commits. Any commercial version of this tool would be developed
in a separate private repository, not in this public one.

Architecture reference: eCapture by CFC4N (https://github.com/gojue/ecapture).
All code was written independently from public architecture descriptions; no
upstream source code was copied. This is an unofficial project with no
affiliation to gojue/ecapture. The `SEC("license")` declarations in `kern/*.c`
are eBPF kernel requirements, not a license grant for this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). In short: **the commercial path
takes no external pull requests**; documentation, tests and examples are
welcome, and accepted contributions carry a lightweight CLA statement so
they can travel with a future closed-source or dual-licensed edition
without copyright disputes.
