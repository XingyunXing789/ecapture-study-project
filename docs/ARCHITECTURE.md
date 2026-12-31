# Architecture

This document explains **why the code is shaped the way it is**: which module
owns which responsibility, which direction dependencies may point, and how to
extend or debug the system. It is the map you keep in your head when you plan a
change — so that "add a feature" means "add a module", not "rewrite everything".

> Study context: this layout re-implements the architecture of
> [gojue/ecapture](https://github.com/gojue/ecapture) (by CFC4N) independently.
> The goal is to understand the architecture, not to copy the code.

## Diagrams

Self-contained SVGs under `docs/diagrams/` — the same picture for every reader,
no rendering toolchain required:

| Diagram | What it answers |
|---|---|
| [layers.svg](diagrams/layers.svg) | Which layer owns what, and why arrows point down only |
| [probe-registration.svg](diagrams/probe-registration.svg) | Why probes import the factory instead of the reverse (inversion of control) |
| [run-lifecycle.svg](diagrams/run-lifecycle.svg) | The six steps of one run and who cleans up at each step |
| [dataflow.svg](diagrams/dataflow.svg) | How one kernel event becomes text, JSON, CSV or a pcapng frame |
| [quality-gates.svg](diagrams/quality-gates.svg) | The five CI gates every change must pass |
| [config-precedence.svg](diagrams/config-precedence.svg) | Flag > YAML file > default, and why YAML fields are pointers |
| [validate-revalidate.svg](diagrams/validate-revalidate.svg) | Why `Validate` rebuilds derived fields on every call (stale filter regexp) |
| [fail-loud.svg](diagrams/fail-loud.svg) | Four settings that used to fail silently, and the explicit contract now |
| [registry-order.svg](diagrams/registry-order.svg) | Why the probe registry sorts its names instead of trusting map order |
| [runner-boundary.svg](diagrams/runner-boundary.svg) | `runtime.Runner` as a library: required inputs, optional `Log`, returned errors |

## The problem this architecture solves

The naive way to build an eBPF capture tool is one directory with a `main.go`
that does everything: parses flags, loads eBPF programs, reads ring buffers,
decodes protocols, prints output. It works — until you add the second
capture module. Then the third. Every new protocol drags another `switch`
into the loop, output code learns about each probe's fields, and a change in
one module breaks another. That is the "AI-generated spaghetti" failure mode:
features are glued, not layered, so the cost of the next feature grows
instead of staying constant.

The fix is a single rule: **the framework knows contracts, not modules.**

## Module map

| Package | Responsibility | May import (project-internal) |
|---|---|---|
| `main.go` | process entry, 3 lines | `cli` |
| `cli` | `cobra` bootstrap, signal handling | `cli/cmd` |
| `cli/cmd` | parse flags, build config, hand over to Runner | `config`, `factory`, `runtime`, blank imports of `probe/*` |
| `internal/runtime` | the capture lifecycle: wire probe → dispatcher → writers, run until done | `config`, `domain`, `events`, `factory`, `output` |
| `internal/factory` | probe registry (name → constructor) | `domain` |
| `internal/probe/*` | one capture module per package: eBPF attach, decode into `domain.Event` | `domain`, `factory` (registration only), `ebpfutil` (eBPF support) |
| `internal/events` | dispatcher: pulls events, applies the regex matcher, fans out to writers | `domain`, `output` |
| `internal/output` | encoders (text/json/csv/pcapng) and writers (stdout/file) | `domain` |
| `internal/config` | validated settings, YAML loading, flag > file > default precedence | — |
| `internal/domain` | the contracts: `Event`, `Probe`, `Configuration`, `StreamChunk` | — (nothing) |
| `internal/ebpfutil` | kernel-side pid/comm filter map loading, shared by the real probes | — (stdlib / cilium only) |
| `internal/archtest` | architecture conformance tests (see below) | — |
| `kern/*.c` | eBPF programs, compiled to objects, loaded by `probe/*/bpf_linux.go` | — |

Two ideas keep this table small:

1. **`domain` is the bottom layer.** It defines the four interfaces everyone
   else speaks (`Event`, `Probe`, `Configuration`, `StreamChunk`) and imports
   no project package. It also stays standard-library-only: a third-party
   dependency in the contracts would pull an implementation library into
   every layer, including mocks and the CLI. Because every layer depends only
   on contracts, replacing a probe or an encoder never touches its neighbors.
2. **Probes self-register.** Each probe package has a `register.go` whose
   `init()` calls `factory.RegisterProbe("bash", NewProbe)`. The factory
   learns about new modules at import time, so *adding a probe is a new
   directory plus one blank import in `cli/cmd` — zero framework changes.*

## Data flow

```mermaid
flowchart LR
    subgraph kernel[Linux kernel]
        TP[tracepoints / uprobes] --> RB[(ringbuf)]
    end
    subgraph probe["internal/probe/<name>"]
        A[attach eBPF] --> B[read ringbuf]
        B --> C[decode bytes -> Event]
    end
    RB --> B
    C -->|"chan domain.Event"| D
    subgraph events[internal/events]
        D[Dispatcher] -->|matcher: --filter regex| E{encoder}
    end
    E -->|text / json / csv / pcapng| W1[stdout]
    E -->|same bytes| W2[--output-file]
```

On Windows (or `--dry-run`), the same pipeline runs with a mock generator in
place of the kernel box — same `Probe` interface, same dispatcher, same
encoders. That is what makes the framework testable without root or Linux.

The pcapng encoder has one format-specific contract worth remembering: the
interface block declares no `if_tsresol`, so the default resolution is
10^-6. An enhanced packet block therefore stores one 64-bit microsecond count
since the epoch, split into high and low words — not the seconds/microseconds
pair used by classic pcap. Confusing the two layouts makes Wireshark show
packets near 1970; `internal/output/pcapng_test.go` asserts the exact split.

The same encoder synthesizes IPv4/TCP frame(s) per event with `DLT_RAW` link
type. Both the IPv4 header checksum and the TCP checksum (over the IPv4
pseudo-header plus the TCP segment) must be valid RFC 1071 checksums: a zero
TCP checksum makes Wireshark reject the frame, so follow-stream cannot
reassemble the captured plaintext. `TestPcapngTCPChecksumIsValid` verifies the
checksum property for both directions. Because IPv4 total length is a 16-bit
field, encoding caps each frame at 65495 payload bytes (65535 minus the 20-byte
IPv4 and 20-byte TCP headers) and splits larger plaintext events into multiple
enhanced packet blocks with contiguous per-direction TCP sequence numbers;
otherwise `uint16(total)` wraps and the packet is malformed.
`TestPcapngSplitsOversizedPayloadIntoValidFrames` checks the frame sizes,
checksums, sequence continuity, and reassembled payload across chunks.

Probe decoders treat captured bytes as untrusted input: a truncated or
corrupted read can carry arbitrary length prefixes (for example a huge RESP
array count). `redis.DecodeRESP` therefore bounds slice preallocation by the
available payload and a fixed cap rather than trusting the declared element
count, while still keeping every complete element parsed so far.

The frame payload comes from `domain.StreamChunk` (`Payload()` and
`Direction()`), never from `Fields()` or `String()`. `tls.Event` and
`gotls.Event` both assert that contract at compile time, so a plaintext probe
that forgets it cannot silently export `String()` headers as pcapng packet
data; `TestGoTLSEventsHonorStreamChunkContract` guards the end-to-end behavior.

## Lifecycle of one run

```mermaid
sequenceDiagram
    participant U as user
    participant C as cli/cmd
    participant R as runtime.Runner
    participant F as factory
    participant P as Probe
    participant D as Dispatcher

    U->>C: ecapture-study bash --output json
    C->>C: parse flags, load YAML (flag > file > default)
    C->>R: Runner.Run(ctx)
    R->>F: CreateProbe("bash")
    F-->>R: probe (registered in init())
    R->>P: Initialize(ctx, cfg)   // validate, open maps; no capture yet
    R->>P: Start(ctx)            // attach eBPF, start ringbuf reader
    loop until ctx cancelled or --max-events
        P-->>D: Event
        D->>D: apply --filter matcher
        D-->>U: encoded line(s)
    end
    R->>P: Stop(ctx), Close()
    R-->>U: "N events, M filtered out" + top sources
```

Note the deliberate split between `Initialize` (prepare, fail fast on bad
config) and `Start` (begin capture). A probe that cannot initialize must never
half-start; a probe that started must always be stopped from `Runner.Run`,
which owns the whole lifecycle so nothing leaks.

The cleanup contract is symmetric with those two phases: `Close` is guaranteed
after a successful `Initialize`, even if `Start` fails, because `Initialize`
may already have loaded eBPF objects or opened maps. `Stop` is only called
after `Start` succeeds, and deferred calls guarantee `Stop` runs before
`Close`. The same ownership applies to `--output-file`: validation runs before
any resource is created, and the file writer is deferred immediately after it
is opened, so a failed start or dispatcher error cannot leak the handle or
leave an empty file behind. `output.FileWriter.Close` is idempotent because
both the dispatcher and the runner may close it.
`internal/runtime/runner_test.go` asserts the dispatcher-error path, the
failed-`Start` path, and early validation.

The same ownership rule applies to `--max-events`: `events.Limit` forwards
events from its own goroutine, so `Runner.Run` derives a cancelable context and
cancels it on every return. A dispatcher error or early stop cannot leave a
forwarder blocked on an abandoned channel. Probe event generators (including
the dry-run mocks, including `gotls`'s single generator) obey the mirror image
of that contract: every send selects on the probe's context, and the generator
closes `Events()` and clears its `IsRunning` state on every exit path. Otherwise
an abandoned full channel would strand the producer goroutine after the
dispatcher has already stopped reading. A generator that owns `Events()` is
single-use: `Start` rejects a second call so `close(Events())` cannot happen
twice. Across **every** registered probe, `Start` rejects an uninitialized
instance while `Stop`, `Close` and `IsRunning` must be safe before
`Initialize` and after a failed `Initialize`; the facade implementations
(`bash`, `zsh`, `tls`, `mysql`, `redis`) release a previous probe context when
re-initialized so callers can reuse an instance without leaking contexts.
`TestRegisteredProbesHonorUninitializedLifecycle` in `internal/runtime`
enforces this contract against all production probes.

A probe instance is also reusable across runs: `Initialize` allocates a fresh
`Events()` channel for every run, because the generator closes the channel it
was given when the run ends — reusing that closed channel would panic on the
next send or close. The generator captures its channel at `Start`, so a later
`Initialize` can only swap the field for the next run, never redirect an
exiting generator. Each initialized run accepts exactly one `Start`; a second
call returns an error instead of spawning another generator that would close
the same channel twice. `TestRegisteredProbesCanBeReusedAcrossRuns` enforces
both properties for every dry-run capable probe.

### Validation is a contract, not a repair

`CommonConfig.Validate` is the single gate between parsed settings and the
runtime, and it has to hold three properties (see
[validate-revalidate.svg](diagrams/validate-revalidate.svg) and
[fail-loud.svg](diagrams/fail-loud.svg)):

1. **No silent fallback.** A value the user typed is either honoured or
   rejected with an error. A negative `--max-events` used to reach
   `events.Limit`, where `n <= 0` disables the limit — the capture ran forever
   while the user believed a limit was set. `Validate` now rejects it; `0`
   still means unlimited.
2. **Re-entrant.** `Runner.Run` validates on every run and each probe validates
   again in `Initialize`, so a `*CommonConfig` can be validated several times.
   Derived fields (`FilterRe`) are rebuilt from scratch each time; clearing
   `Filter` also clears the compiled regexp, otherwise a reused config would
   keep filtering with a pattern it no longer contains.
3. **Unknown input fails loudly.** `config.LoadFile` rejects unknown keys,
   rejects a second YAML document (previously ignored, dropping half of the
   file), and treats an empty or comment-only file as "no overrides" instead of
   surfacing a raw `EOF`.

The same "no silent failure" rule applies to the library boundary of
`runtime.Runner` ([runner-boundary.svg](diagrams/runner-boundary.svg)): `Cfg`
and `Type` are required, `Log` is optional (nil falls back to `io.Discard`
instead of panicking in `fmt.Fprintf`), and every failure is returned to the
caller — only `cli/cmd` prints errors and exits.

`factory.SupportedProbes` returns names sorted, never in Go map order
([registry-order.svg](diagrams/registry-order.svg)), so `list` output and the
"unknown probe type" error message are stable across runs.

## The rules are executable

Everything above is enforced by `internal/archtest/architecture_test.go`,
which runs in CI with the unit tests. The checks always inspect the
**GOOS=linux dependency graph**, on every platform: the Linux graph is the
superset, because only there do the `bpf_linux.go` files (and their imports)
exist — a violation hidden behind a build constraint fails on any laptop,
not only on Linux CI.

The checks:

1. `internal/domain` imports no project package (bottom layer).
1b. `internal/domain` imports no third-party package either (stdlib only).
2. Probe packages never import each other (siblings, not dependents).
3. Probes import only `domain`, `factory`, and `ebpfutil` (the shared eBPF
   support library).
4. Low-level packages never import `cli` or `runtime` (dependencies point downward).
5. Only `cli`, `runtime`, and probes touch `factory` (registration points).
6. The CLI layer imports only `config`, `factory`, `runtime`, and probe
   blank imports (parsing stays thin).
7. No new top-level packages outside `cli/` and `internal/`.

If you break a rule, the failure message names the offending import — fix
the design, do not silence the test. Rules that live in a document rot;
rules that fail the build are maintained by everyone for free.

## eBPF object contract

`internal/ebpfcheck/objects_linux_test.go` runs on Linux CI, after
`scripts/build-bpf.sh` has compiled the objects. It parses every `.o` with
`cilium/ebpf` (the same loader the probes use) and asserts that every
`Programs[...]` / `Maps[...]` name the Go side looks up actually exists in the
object. A rename in `kern/*.c` that previously caused a runtime
"program not found in object" now fails a test instead. It skips on machines
without compiled objects, so Windows developers are unaffected.

## How to add a new probe (the payoff)

Example: a `postgres` probe. You touch **one new directory and one line**:

1. `kern/postgres_kern.c` — the eBPF program (e.g. tracepoint on `read`).
2. `internal/probe/postgres/` — five files:
   - `event.go`: struct implementing `domain.Event` (+ `StreamChunk` if it
     carries directional plaintext),
   - `probe.go`: lifecycle, ringbuf reading, decoding,
   - `bpf_linux.go` / `bpf_other.go`: load/attach the object; stub elsewhere,
   - `mock.go` (optional): same-interface generator for dry-run/tests,
   - `register.go`: `func init() { factory.RegisterProbe("postgres", NewProbe) }`.
3. `cli/cmd/postgres.go`: one cobra command calling `runtime.Runner` — copy of
   `bash.go` with names changed.
4. One blank import in an existing command file so `init()` runs.

Nothing in `factory`, `events`, `output`, `runtime`, or `domain` changes. The
compile-time assertion `var _ domain.Event = (*Event)(nil)` in each probe
guarantees the contract at build time; the archtest guarantees the boundaries.

## How to debug when something goes wrong

- **"unknown probe type"** — the package was never imported, so `init()` never
  ran. Check the blank import list in `cli/cmd`.
- **No events at all** — walk the pipeline backwards: is the probe running
  (`IsRunning`)? does the eBPF map receive anything (check `--pid`/`--comm`
  kernel filters — they drop events *before* the ringbuf)? is `--filter`
  regex matching what you expect? Only then suspect decoding.
- **Events stop under load** — look at the channel buffers and the
  dispatcher drain path; `Stop` is context-aware so shutdown drains first.
- **Wrong output for a new probe** — the bug is in your `Event.Fields()` /
  `String()`, not in the encoders; encoders are format-only and already
  tested. This is the point of the boundary.
- **CI fails on archtest** — you added an import the architecture forbids.
  Reread the failing rule above; move the shared code into `domain` or
  behind an interface instead of suppressing the test.

## Where the design is heading

- `gotls` is still mock-only: a real implementation needs uprobes on Go
  binaries (`crypto/tls` internals, DWARF/`.gopclntab` symbol resolution) —
  the next meaningful milestone.
- The `--dry-run` mock path and the real path must stay behaviorally
  identical (mocks honor kernel-side `--pid`/`--comm` filtering) so tests on
  Windows predict real captures on Linux.
