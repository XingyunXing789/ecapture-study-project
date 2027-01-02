# Architecture

This document explains **why the code is shaped the way it is**: which module
owns which responsibility, which direction dependencies may point, and how to
extend or debug the system. It is the map you keep in your head when you plan a
change — so that "add a feature" means "add a module", not "rewrite everything".

> Study context: this layout was designed independently by studying the public
> architecture of [gojue/ecapture](https://github.com/gojue/ecapture) (by CFC4N).
> No upstream source code was copied; unofficial project with no affiliation.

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
| [audit-lenses.svg](diagrams/audit-lenses.svg) | How the 0.14.21 gaps were found: four questions asked of real call paths |
| [silent-error-pipeline.svg](diagrams/silent-error-pipeline.svg) | A failed write before/after: logged and ignored vs returned and joined |
| [resource-order.svg](diagrams/resource-order.svg) | Acquire in dependency order, release in reverse; why the output file moved after `Initialize` |
| [facade-extraction.svg](diagrams/facade-extraction.svg) | Five copied probe lifecycles replaced by one `internal/probe/facade` plus five specs |
| [copy-drift.svg](diagrams/copy-drift.svg) | The drift matrix that proved the five copies were already diverging |
| [fitness-rule-update.svg](diagrams/fitness-rule-update.svg) | How `internal/archtest` classifies the shared facade against the dependency rules |
| [dead-cancel-handle.svg](diagrams/dead-cancel-handle.svg) | The cancel handle that nobody listened to, and the context ownership chain that replaced it |
| [csv-schema-freeze.svg](diagrams/csv-schema-freeze.svg) | CSV freezes its columns on the first event; unknown fields and reserved names now fail loudly |
| [nil-at-the-boundary.svg](diagrams/nil-at-the-boundary.svg) | Reject nil at the constructor and `Initialize`, not at the later crash site |
| [last-copy-retires.svg](diagrams/last-copy-retires.svg) | `gotls` joins the shared facade; `hello` stays standalone on purpose |
| [share-or-standalone.svg](diagrams/share-or-standalone.svg) | Decision guide: accidental duplication is shared, essential differences stay visible |
| [mock-drift-audit.svg](diagrams/mock-drift-audit.svg) | How the 0.14.23 gaps were found: six mock copies, only one with a lock or a stopping `Close` |
| [stop-handshake.svg](diagrams/stop-handshake.svg) | Why `Stop` now cancels and waits for `done` instead of returning early |
| [close-stops-run.svg](diagrams/close-stops-run.svg) | `Close` stops a running probe before releasing its `Impl`, and releases it once |
| [probe-state-machine.svg](diagrams/probe-state-machine.svg) | The five facade states and every action's outcome, replacing two booleans |
| [mock-generator-seam.svg](diagrams/mock-generator-seam.svg) | Probe packages keep scripts; `facade.Generator` owns the goroutine machinery once |
| [contract-matrix.svg](diagrams/contract-matrix.svg) | One contract test per invariant, run against all probes; a new column exposes drift |
| [registry-fail-fast.svg](diagrams/registry-fail-fast.svg) | How the 0.14.24 gap was found: seven swallowed registration errors, and what a duplicate probe type would silently do |
| [error-surfacing-layers.svg](diagrams/error-surfacing-layers.svg) | Error policy per lifecycle stage: programmer errors panic at startup, runtime errors return, cleanup errors join |
| [hello-contract-audit.svg](diagrams/hello-contract-audit.svg) | The same three contract questions asked of the kernel probe - every cell red before 0.14.24 |
| [hello-joins-facade.svg](diagrams/hello-joins-facade.svg) | Two hand-written platform Probe structs retire; the facade owns the lifecycle, the package keeps the kernel plumbing |
| [kernel-stop-handshake.svg](diagrams/kernel-stop-handshake.svg) | The kernel handshake: cancel, unblock (`rd.Close()`), wait - one extra step than the mock |
| [contract-matrix-complete.svg](diagrams/contract-matrix-complete.svg) | The contract matrix is complete: seven probes, one lifecycle owner, no exceptions left |
| [five-probe-audit.svg](diagrams/five-probe-audit.svg) | How the 0.14.25 gap was found: hello's post-fix contract questions re-asked of the five remaining kernel probes - the same three cells red in every one |
| [parked-reader-trap.svg](diagrams/parked-reader-trap.svg) | Why cancel alone cannot stop a kernel reader: `ringbuf.Read` parks in the kernel, sees no cancellation, and wakes only on the next event or on `rd.Close()` |
| [runstate-promotion.svg](diagrams/runstate-promotion.svg) | hello's package-local `runState` promoted to `facade.RunState`: one tested handshake moves next to the mock `Generator`, five hand-written copies retire |
| [kernel-stop-sequence.svg](diagrams/kernel-stop-sequence.svg) | The shared kernel stop sequence: `Stop` cancels, the unblock hook closes the reader, `done` closes last - when it returns, the reader is gone and `Events()` is closed |
| [rollback-leak.svg](diagrams/rollback-leak.svg) | `Start` failure ladders in the kernel probes: the `ringbuf.NewReader` rollback closed the collection but left attached uprobe links behind; now every rung releases what that rung attached |
| [one-handshake-six-probes.svg](diagrams/one-handshake-six-probes.svg) | Before/after: six kernel probes each with their own cancel-only `Stop` and raced `running` bool, versus one mutex-guarded `facade.RunState` |
| [dry-run-binding-audit.svg](diagrams/dry-run-binding-audit.svg) | How the 0.14.26 gap was found: tracing `--dry-run` from cobra registration through `File.Apply` to each command's run handler |
| [dry-run-config-seam.svg](diagrams/dry-run-config-seam.svg) | Before/after: gotls's private `gotlsDryRun` versus one shared `probeCfg.DryRun` write target |
| [single-config-source-of-truth.svg](diagrams/single-config-source-of-truth.svg) | Architecture idea: one `CommonConfig` at the CLI boundary where flags, YAML and defaults converge |
| [config-precedence-guard.svg](diagrams/config-precedence-guard.svg) | Three executable tests and their mutation checks that lock the flag > file > default seam |
| [dry-run-filter-audit.svg](diagrams/dry-run-filter-audit.svg) | How the 0.14.27 gap was found: reading the dry-run parity contract, inspecting `Configure`/`gen.Run` in six mocks, and failing only on `gotls` |
| [gotls-filter-seam.svg](diagrams/gotls-filter-seam.svg) | Before/after: an empty `Configure` and `nil` match predicate versus reading `processFilter` and delegating to `facade.MatchProcess` |
| [process-filter-parity.svg](diagrams/process-filter-parity.svg) | Architecture idea: one `--pid`/`--comm` invariant with two upstream execution surfaces (kernel `skip_event` and mock `MatchProcess`) |
| [filter-guard-mutations.svg](diagrams/filter-guard-mutations.svg) | Four injected regressions proving the cross-probe filter guard catches missing storage, missing predicate, and either predicate clause |
| [pid-truncation-audit.svg](diagrams/pid-truncation-audit.svg) | How the 0.14.28 width defect was found: `--pid 4294967296` becomes `0` in the kernel's u32 filter map ("any process") while the mock compares the full uint64 and matches nothing |
| [pid-guard-boundary.svg](diagrams/pid-guard-boundary.svg) | Optimization logic: `config.Validate` rejects pids above `math.MaxUint32` once, at the boundary both surfaces share; `ApplyProcessFilter` re-checks as defense in depth |
| [hello-silent-flags.svg](diagrams/hello-silent-flags.svg) | How the 0.14.28 ownership defect was found: seven probe commands advertise `--pid`/`--comm`, six impls read them, `hello`'s `Configure` was a no-op |
| [hello-userspace-filter.svg](diagrams/hello-userspace-filter.svg) | Architecture: `hello` has no `filter_cfg` map, so its `peerFilter` runs in userspace between parsing the record and sending on `Events()` |
| [filter-surface-parity.svg](diagrams/filter-surface-parity.svg) | Architecture idea: one process rule, three execution surfaces (kernel `skip_event`, mock `MatchProcess`, hello `peerFilter`), with `Validate` as the shared boundary contract |
| [seam-audit-map.svg](diagrams/seam-audit-map.svg) | The two 0.14.28 defects as two seams (width and ownership) and the rule they share: every narrowing and every hand-off needs one owner that checks the contract |
| [knob-audit.svg](diagrams/knob-audit.svg) | How the 0.14.29 `--debug` defect was found: every config knob traced to its consumer; `--debug` had a flag, YAML key, field and getter but zero call sites |
| [debug-pipeline-tap.svg](diagrams/debug-pipeline-tap.svg) | Architecture: `Runner` gates `[debug]` diagnostics on `GetDebug()` at three observation points (config, pipeline, every source) and writes them to `Log` only |
| [mock-comm-ruler.svg](diagrams/mock-comm-ruler.svg) | How the 0.14.29 fixture defect was found: `TASK_COMM_LEN` is 16 bytes including NUL, yet `tls`/`gotls` mocks emitted 17-byte process names |
| [comm-parity-chain.svg](diagrams/comm-parity-chain.svg) | Optimization logic: the exact `--comm` of the mock's own identity was rejected by `Validate` before reaching `MatchProcess`; shortened fixtures complete the chain |
| [comm-bytes-vs-chars.svg](diagrams/comm-bytes-vs-chars.svg) | Why the `--comm` error said characters: five CJK runes are 15 bytes (accepted) while six runes plus one byte is 16 (rejected); both messages now say bytes |
| [guard-mutation-matrix.svg](diagrams/guard-mutation-matrix.svg) | Round 0.14.29 proof map: 3 failing tests first, then 8 single-guard mutations and the test that caught each, 8/8 killed |
| [close-ready-audit.svg](diagrams/close-ready-audit.svg) | How the 0.14.30 gap was found: auditing every state × transition of `facade.Probe` for a release that matches each `Initialize` acquisition |
| [ready-close-leak.svg](diagrams/ready-close-leak.svg) | Before/after: `Close` from `Ready` released the `Impl` but left `p.ctx` live with its `AfterFunc` watch versus cancelling and clearing all handles |
| [resource-ownership-pairs.svg](diagrams/resource-ownership-pairs.svg) | Architecture idea: a resource ledger pairing each facade acquisition with its release owner on every exit path, not just the happy path |
| [close-guard-mutations.svg](diagrams/close-guard-mutations.svg) | Round 0.14.30 proof map: the failing-before test and two single-guard mutations it kills |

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
| `internal/probe/*` | one capture module per package: eBPF attach, decode into `domain.Event` | `domain`, `factory` (registration only), `ebpfutil` (eBPF support), `probe/facade` |
| `internal/probe/facade` | shared probe lifecycle for all seven probes (six mocks plus `hello`), the mock `Generator`, and the kernel reader handshake `RunState` | `domain` only |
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
the dry-run mocks, including `gotls`'s mock) obey the mirror image
of that contract: every send selects on the probe's context, and the generator
closes `Events()` and clears its `IsRunning` state on every exit path. Otherwise
an abandoned full channel would strand the producer goroutine after the
dispatcher has already stopped reading. A generator that owns `Events()` is
single-use: `Start` rejects a second call so `close(Events())` cannot happen
twice. Since 0.14.23 the stop/close side of that contract is enforced too:
`Stop` cancels the run context and waits until the generator goroutine has
exited, and `Close` stops a running probe before releasing its `Impl`
([stop-handshake.svg](diagrams/stop-handshake.svg),
[close-stops-run.svg](diagrams/close-stops-run.svg)). Across **every** registered probe, `Start` rejects an uninitialized
instance while `Stop`, `Close` and `IsRunning` must be safe before
`Initialize` and after a failed `Initialize`; the facade implementations
(`bash`, `zsh`, `tls`, `mysql`, `redis`, `gotls`) cancel the previous probe
context and release the previous `Impl` when re-initialized, so callers can
reuse an instance without leaking contexts or resources.
`TestRegisteredProbesHonorUninitializedLifecycle` in `internal/runtime`
enforces this contract against all production probes; since 0.14.22 the
shared `internal/probe/facade` is the single implementation behind six
facades. `TestRegisteredProbesRejectNilConfig` adds the missing boundary
rule: every probe returns an error for a nil configuration on every platform
([nil-at-the-boundary.svg](diagrams/nil-at-the-boundary.svg)).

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

A fourth rule follows from that pipeline: **one holder per configuration
field** ([single-config-source-of-truth.svg](diagrams/single-config-source-of-truth.svg)).
`cli/cmd` owns a single `probeCfg config.CommonConfig`; cobra flags bind
directly into it, `PersistentPreRunE` applies YAML overrides into it, and every
command's run handler plus `runtime.Runner` read that same object. `gotls` once
bound `--dry-run` to a private `gotlsDryRun` global, so `dry-run: true` in a
config file updated `probeCfg.DryRun` while `runGoTLS` still read `false` and
rejected the run
([dry-run-binding-audit.svg](diagrams/dry-run-binding-audit.svg),
[dry-run-config-seam.svg](diagrams/dry-run-config-seam.svg)). Binding all
commands to the shared struct removes the second source of truth entirely;
`cli/cmd/config_test.go` enforces the seam on every command and checks the
end-to-end decision
([config-precedence-guard.svg](diagrams/config-precedence-guard.svg)).

The same "no silent failure" rule applies to the library boundary of
`runtime.Runner` ([runner-boundary.svg](diagrams/runner-boundary.svg)): `Cfg`
and `Type` are required, `Log` is optional (nil falls back to `io.Discard`
instead of panicking in `fmt.Fprintf`), and every failure is returned to the
caller — only `cli/cmd` prints errors and exits.

Since 0.14.21 that rule covers the output pipeline and teardown as well
([audit-lenses.svg](diagrams/audit-lenses.svg),
[silent-error-pipeline.svg](diagrams/silent-error-pipeline.svg)):

- **Writer errors are never swallowed.** `events.Dispatcher` used to log a
  failed `Write` to stderr and keep looping, so a full disk or closed file lost
  every later event while `Run` returned nil and the CLI exited 0. Now the
  first write error stops the run and is returned; `closeWriters` closes every
  writer even if an earlier `Close` fails, and `errors.Join` attaches those
  failures to the run error. The dispatcher no longer writes to `os.Stderr`
  itself.
- **Cleanup errors are part of the result.** `Runner.Run` used to discard
  `probe.Stop` and `probe.Close` errors with `_ =`. It now joins them (plus a
  late output-file close failure) with the primary error, so a failed detach
  after an otherwise clean capture exits non-zero.
- **Artifacts appear only after the step they depend on succeeded.** The
  output file used to be opened before `probe.Initialize`, so a failed
  initialization left an empty `events.log` behind. Writers now open after a
  successful `Initialize` and before `Start`
  ([resource-order.svg](diagrams/resource-order.svg)).
- **A nil `Cfg` is an error, not a panic.** `Runner.Run` returns
  `runtime: Runner.Cfg must not be nil` for a nil runner or nil configuration.

### One lifecycle, six probes

`bash`, `zsh`, `tls`, `mysql` and `redis` share the same mock/eBPF shape. Each
package used to carry its own ~117-line copy of the facade (fresh channel per
run, cancel the previous context on re-`Initialize`, `Start` guards, nil-safe
`Stop`/`Close`/`IsRunning`). The copies had already drifted — `tls` used a
256-event buffer, only three of five carried a `sync.Mutex`
([copy-drift.svg](diagrams/copy-drift.svg)).

The lifecycle now lives once in `internal/probe/facade`
([facade-extraction.svg](diagrams/facade-extraction.svg)). A probe package
declares a `facade.Spec` (`Name`, `Buffer`, `NewImpl(dryRun)`) and keeps only
what is genuinely probe-specific: its `Event`, `mockImpl`, `bpfImpl` (Linux or
stub), `register.go`, and a `processFilter` type alias so its mock and eBPF
files keep reading `--pid`/`--comm` from `domain.Configuration` without
importing `config`. `facade.Impl` is the four-method contract between the
shared lifecycle and a per-probe implementation. The 586 lines of duplicated
facade became 139 lines of specs plus a 151-line facade, and the runtime
contract tests now exercise one implementation for all probes.

`gotls` was the last package still carrying its own `Probe` struct (145
lines). It now declares a 28-line `facade.Spec` plus a 91-line mock
implementation ([last-copy-retires.svg](diagrams/last-copy-retires.svg)). The
migration came after fixing the shared facade itself: `Initialize` used to
store a cancel handle for a context nobody selected on, so `Stop` only worked
because each `Impl` cancelled its own private context. `Start` now derives the
run context from both its caller's context and the probe context
(`context.AfterFunc`), and a re-`Initialize` stops and closes the previous
`Impl` before replacing it ([dead-cancel-handle.svg](diagrams/dead-cancel-handle.svg)).
`hello` stayed standalone through 0.14.23 because it is a kernel-only probe
with no mock; 0.14.24 re-audited that decision by asking the same three
contract questions, found every cell red
([hello-contract-audit.svg](diagrams/hello-contract-audit.svg)), and migrated
it onto the facade - the last lifecycle copy retired
([hello-joins-facade.svg](diagrams/hello-joins-facade.svg)). What hello keeps
is only what is genuinely platform-specific: loading the embedded eBPF
object, attaching the tracepoint, and a reader goroutine whose exit
handshake needs one ingredient a mock does not - an unblock hook that closes
the ringbuf reader, because `ringbuf.Read` parks in the kernel and does not
observe context cancellation
([kernel-stop-handshake.svg](diagrams/kernel-stop-handshake.svg)). The
decision rule in [share-or-standalone.svg](diagrams/share-or-standalone.svg)
is a hypothesis with a shelf life: re-ask it instead of trusting the old
diagram.

The shelf life expired one round later, in the best possible way. The 0.14.25
audit re-asked hello's post-fix contract questions of the five kernel probes
that still had their own plumbing - bash, zsh, tls, mysql, redis - and every
one failed the same three cells
([five-probe-audit.svg](diagrams/five-probe-audit.svg)): cancel-only `Stop`
against a reader parked in `ringbuf.Read`
([parked-reader-trap.svg](diagrams/parked-reader-trap.svg)), an `Events()`
channel nobody ever closed, and a plain `running` bool written by the reader
goroutine and read by `IsRunning`. hello's 0.14.24 fix had been correct but
local - exactly the shape the share-or-standalone rule warns about, just one
floor down: the lifecycle had been shared, the kernel handshake had not. So
hello's package-local `runState` was promoted to `facade.RunState`, next to
the mock `Generator` it mirrors
([runstate-promotion.svg](diagrams/runstate-promotion.svg)), and all six
kernel probes now run their reader goroutine through it
([kernel-stop-sequence.svg](diagrams/kernel-stop-sequence.svg),
[one-handshake-six-probes.svg](diagrams/one-handshake-six-probes.svg)).
Because the type is platform neutral, its six tests run on every OS - the
kernel plumbing of all six probes is now mutation-checked on Windows, not
merely compiled with `GOOS=linux`. The same audit caught a rollback ladder
rung: a failed `ringbuf.NewReader` in `Start` closed the collection but left
the already-attached uprobe links behind
([rollback-leak.svg](diagrams/rollback-leak.svg)).

### The mock loop is machinery, not per-probe code

Moving six probes onto `facade.Probe` left the layer below it untouched: each
`mock.go` still carried its own copy of the same run loop (ticker, send-select,
`close(ch)`, cancel func, running flag), and the copies had drifted again.
Only `gotls` guarded its cancel func with a mutex and only `gotls` made
`Close` stop the run; none of the six made `Stop` wait for the goroutine
([mock-drift-audit.svg](diagrams/mock-drift-audit.svg)). The audit question
was the same one used for the facade: *after `Stop` or `Close` returns, who
owns the generator goroutine?*

Two shared pieces now answer it once
([mock-generator-seam.svg](diagrams/mock-generator-seam.svg)):

- `facade.Generator` (`internal/probe/facade/generator.go`) owns the run:
  run-once guard, ticker pacing, `MatchProcess` filtering (exact pid, comm
  prefix), context-aware send, closing `Events()` exactly once, and the exit
  handshake `close(ch) -> running=false -> cancel() -> close(done)` where
  `done` is closed last. `Stop` cancels and waits for `done`, so when it
  returns `IsRunning()` is false, `Events()` is closed and no goroutine is
  left ([stop-handshake.svg](diagrams/stop-handshake.svg)). `Close` is
  `Stop`, so a closed mock never leaves a live goroutine behind. A probe
  package now supplies only its script: a `[]facade.Sample`, an interval and
  an optional match; the six mock files shrank from 580 to 382 lines.
- `facade.Probe` tracks the lifecycle in one explicit `state`
  (`New`, `Ready`, `Running`, `Stopped`, `Closed`) instead of the booleans
  `impl != nil` and `started`
  ([probe-state-machine.svg](diagrams/probe-state-machine.svg)). `Start`
  after `Stop` now says the probe is stopped, `Start` after `Close` says it
  is closed, `Initialize` rejects a nil `Impl` returned by `NewImpl` instead
  of panicking on `Configure`, and `Close` on a running probe stops the run
  first, joins stop and close errors, releases the `Impl` exactly once and
  cancels the run context even when `Impl.Stop` fails
  ([close-stops-run.svg](diagrams/close-stops-run.svg)).
  `Initialize` itself allocates a probe-scoped context with a
  `CancelCauseFunc`, a fresh `Events()` channel and an `Impl`. The ownership
  rule for 0.14.30 is that **every acquisition has a named release on every
  exit path**: `Stop` cancels `p.ctx` and `p.stopRun`, `Close` cancels `p.ctx`
  even when `Start` was never called (otherwise a `Ready` probe closed under
  `context.Background()` leaves the context and its `AfterFunc` watches alive
  forever), and both clear the handles so a later `Initialize` starts clean
  ([close-ready-audit.svg](diagrams/close-ready-audit.svg),
  [ready-close-leak.svg](diagrams/ready-close-leak.svg),
  [resource-ownership-pairs.svg](diagrams/resource-ownership-pairs.svg)).
  `TestCloseCancelsProbeContextWhenNeverStarted` pins the probe context
  cancellation, the `Impl.Close` call and `Close` idempotence; two
  single-guard mutations are both killed
  ([close-guard-mutations.svg](diagrams/close-guard-mutations.svg)).

Drift is caught by contract tests, not by reading six files: `Stop` must be
synchronous and `Close` must stop the generator. The new
`TestRegisteredProbesStopIsSynchronous` and
`TestRegisteredProbesCloseStopsRunningGenerator` run those two invariants
against every dry-run probe; seen as a matrix they turn a single probe's
behaviour into a six-probe obligation
([contract-matrix.svg](diagrams/contract-matrix.svg)). Before 0.14.23 both
new columns failed for most probes.

### Dry-run process-filter parity

`--pid` (exact match) and `--comm` (prefix match, at most 15 bytes) are one
invariant with two upstream execution surfaces
([process-filter-parity.svg](diagrams/process-filter-parity.svg)): the kernel
`skip_event` check fed by `ebpfutil.ApplyProcessFilter`, and
`facade.MatchProcess` inside `facade.Generator.Run`. Both drop non-matching
events before they reach `Events()`, so a Windows dry-run predicts a Linux
capture. In 0.14.26 `gotls` was the only mock with an empty `Configure` and a
`nil` match predicate, so `--pid`/`--comm` silently did nothing for it
([dry-run-filter-audit.svg](diagrams/dry-run-filter-audit.svg),
[gotls-filter-seam.svg](diagrams/gotls-filter-seam.svg)). Now
`TestRegisteredMockProbesHonorProcessFilter` runs a pid-mismatch case, a
comm-mismatch case and an unfiltered control against all six mocks; four
mutation checks verify it catches missing storage, a missing predicate, and
either predicate clause
([filter-guard-mutations.svg](diagrams/filter-guard-mutations.svg)).

0.14.28 asked two more questions of the same parameter. **Width:** the flag
is a `uint64`, the kernel `filter_cfg` field is a `u32`, and a value above
`2^32-1` wrapped on the cast (`4294967296` became `0`, the kernel's "any
process" sentinel, silently disabling the filter, while the mocks matched
nothing)
([pid-truncation-audit.svg](diagrams/pid-truncation-audit.svg)).
`config.Validate` now rejects that range at the one boundary every surface
sits behind, and `ebpfutil.ApplyProcessFilter` re-checks it as defense in
depth ([pid-guard-boundary.svg](diagrams/pid-guard-boundary.svg)).
**Ownership:** `addOutputFlags` registers `--pid`/`--comm` on all seven probe
commands, but `hello`'s `Configure` was empty, so the flags were accepted and
silently ignored
([hello-silent-flags.svg](diagrams/hello-silent-flags.svg)). hello's eBPF
object has no `filter_cfg` map, so a platform-neutral `peerFilter` applies
the shared `facade.MatchProcess` rule in userspace, after parsing the ringbuf
record and before sending on `Events()`
([hello-userspace-filter.svg](diagrams/hello-userspace-filter.svg)). There is
now one rule with three execution surfaces - kernel `skip_event`, mock
`MatchProcess`, hello `peerFilter` - and `Validate` narrows both fields
before any of them sees a value
([filter-surface-parity.svg](diagrams/filter-surface-parity.svg)). Both
defects were seams between two representations of one parameter, width and
ownership, and both are covered by the same rule
([seam-audit-map.svg](diagrams/seam-audit-map.svg)).

0.14.29 audited the knobs themselves. Every configuration knob was traced
from flag and YAML key to a consumer; `--debug` had a flag, a YAML key, a
struct field and a getter, but no call site - the advertised verbose logging
changed nothing ([knob-audit.svg](diagrams/knob-audit.svg)). `Runner` is now
the consumer: one gate turns on `[debug]` lines for the normalized
configuration, the encoder/writer pipeline and every event source, written
to `Log` so event streams stay untouched
([debug-pipeline-tap.svg](diagrams/debug-pipeline-tap.svg)). The same audit
asked whether fixtures obey the invariants they stand in for: the `tls` and
`gotls` mocks emitted 17-byte process names against the kernel's 15-byte
`TASK_COMM_LEN` budget ([mock-comm-ruler.svg](diagrams/mock-comm-ruler.svg)),
so passing the mock's own name to `--comm` failed validation and never
reached `MatchProcess` ([comm-parity-chain.svg](diagrams/comm-parity-chain.svg)).
Both fixtures now fit, and the `--comm` error says bytes - the unit the check
actually counts ([comm-bytes-vs-chars.svg](diagrams/comm-bytes-vs-chars.svg)).
Eight mutations, one per guard, were all killed
([guard-mutation-matrix.svg](diagrams/guard-mutation-matrix.svg)).

### Encoders and constructors keep their contracts

- **CSV cannot widen its header.** The first event freezes the column set.
  A later event carrying an unknown field used to have that field silently
  dropped; a field named `time`, `type` or `source` shadowed the built-in
  column. `CSVEncoder.Encode` now returns an error naming the field (and
  suggests `--output json`), while a missing field stays an empty cell
  ([csv-schema-freeze.svg](diagrams/csv-schema-freeze.svg)).
- **Dependencies are checked where they enter.** `events.NewDispatcher`
  rejects a nil encoder or a nil writer instead of panicking on the first
  event, and the non-Linux `hello` stub now rejects a nil configuration like
  the Linux probe and the facade
  ([nil-at-the-boundary.svg](diagrams/nil-at-the-boundary.svg)).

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
2. Probe modules never import each other (siblings, not dependents). The
   shared `internal/probe/facade` is infrastructure, not a module: `isProbe`
   excludes it, while it is still checked by rule 3.
3. Everything under `internal/probe/` (modules and the facade itself) imports
   only `domain`, `factory`, `ebpfutil`, and the shared facade
   ([fitness-rule-update.svg](diagrams/fitness-rule-update.svg)). The facade's
   own import surface is just `domain`.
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
2. `internal/probe/postgres/` — six small files:
   - `event.go`: struct implementing `domain.Event` (+ `StreamChunk` if it
     carries directional plaintext),
   - `probe.go`: every probe - including a kernel-only one without a mock,
     like `hello` - is a `NewProbe()` returning `facade.New(facade.Spec{Name, Buffer, NewImpl})`;
     the shared lifecycle (`Initialize`/`Start`/`Stop`/`Close`/`Events`,
     fresh channel per run, `Close` stops the run) comes from
     `internal/probe/facade`. The `NewImpl` constructor returns the platform
     implementation: eBPF on Linux, a stub that fails in `Start` elsewhere.
   - `bpf_linux.go` / `bpf_other.go`: load/attach the object, or a stub elsewhere,
   - `mock.go` (optional): same-interface generator for dry-run/tests,
   - `register.go`: `func init() { factory.MustRegister("postgres", NewProbe) }`
     - `MustRegister` panics on a duplicate type, because `init()` cannot
       return the error and dropping it would silently run another probe's
       constructor ([registry-fail-fast.svg](diagrams/registry-fail-fast.svg)).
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
