# Changelog

All notable changes to this study project. Versions are chronological
milestones rather than public releases.

## 0.14.31

### Security
- Upgraded the Go toolchain pin in `go.mod` from 1.27.4 to 1.27.5. `govulncheck`
  reported GO-2026-7038 (CVE-2026-97050, excessive memory consumption in
  `encoding/json`) as reachable from `internal/runlog`; the fixed standard
  library ships with Go 1.27.5. CI reads the same version via `go-version-file`.
- Upgraded indirect dependency `golang.org/x/sys` from v0.43.0 to v0.44.0,
  clearing GO-2026-5024 (CVE-2026-39824, integer overflow in
  `golang.org/x/sys/windows.NewNTUnicodeString`) reported by OSV.

### Tooling
- Added project-local, version-pinned quality tools under `.tools/bin`
  (gitignored; no global install or PATH change): `golangci-lint v2.16.0`
  (same version as CI) and `govulncheck v1.11.0`. Makefile gained `tools`,
  `lint` and `vulncheck` targets; Windows users without `make` can invoke the
  binaries directly. Rollback: `rm -rf .tools`.
- CI now runs `govulncheck`, `go test -race ./... -count=1` and validates
  `Dockerfile` with `docker build` after compiling the eBPF objects.

## 0.14.30

### Fixed
- `facade.Probe.Close` on an initialized but never-started probe (state
  `Ready`) released the `Impl` but never cancelled the probe-scoped context
  created by `Initialize`. `Start` was the only path that linked a run context
  to that `CancelCauseFunc`, so with a long-lived parent (for example
  `context.Background()` in an embedded runner) closing a `Ready` probe left
  its context live forever and kept any `context.AfterFunc` watches armed.
  `Close` now cancels that context in the non-running branch too, clears
  `p.cancel` / `p.ctx` / `p.stopRun`, and still calls `Impl.Close` exactly
  once. All seven probes inherit the fix through the shared facade.

### Tests
- `TestCloseCancelsProbeContextWhenNeverStarted` fails before the fix and
  passes after it; it pins both context cancellation (including an
  `AfterFunc` watch) and single `Impl.Close` plus `Close` idempotence.
  Two single-guard mutations (dropping the `Ready` cancel, skipping
  `Impl.Close` on `Ready`) are both killed by this test.

### Docs
- Added four SVG diagrams to `docs/diagrams/`: `close-ready-audit`,
  `ready-close-leak`, `resource-ownership-pairs` and `close-guard-mutations`.

## 0.14.29

### Fixed
- `--debug` was a dead knob: every probe command registered the flag, the
  YAML loader accepted `debug: true`, `CommonConfig` stored it and
  `domain.Configuration` exposed `GetDebug()` - but no code ever called the
  getter, so the advertised "verbose logging" changed nothing (output with
  and without `--debug` was byte-for-byte identical). `runtime.Runner` now
  gates `[debug]` diagnostics on it and writes them to its `Log` writer
  (stderr in the CLI): the effective configuration after `Validate`, the
  output pipeline (encoder type, writer count, regex-filter state) and every
  event source with its count (the normal summary lists only the top three).
  Event streams on stdout / `--output-file` stay untouched.
- `tls` and `gotls` dry-run mocks emitted 17-byte process names
  (`mock-https-client`, `gotls-demo-client`). The kernel's `TASK_COMM_LEN` is
  16 bytes including the NUL, so `bpf_get_current_comm` yields at most 15;
  `config.Validate` rejects a longer `--comm`, which meant the mock's own
  identity could not be selected with an exact `--comm` (`--comm
  mock-https-client` failed validation; only the prefix `--comm
  mock-https` matched) and the fixture described a process that cannot
  exist. The fixtures are now `mock-tls-client` (15 bytes) and
  `gotls-demo-cli` (14 bytes).
- `--comm` length errors said "must be at most 15 characters" while the
  check counts bytes (`len`). With multibyte UTF-8 names the message
  contradicted its own rejection (6 characters reported as exceeding 15
  characters). `config.Validate` and `ebpfutil.ApplyProcessFilter` now say
  bytes and name `TASK_COMM_LEN`.

### Tests
- `TestRunnerDebugEmitsConfigPipelineAndSources` and
  `TestRunnerEmitsNoDebugLinesWithoutDebugFlag` pin both sides of the debug
  gate; `TestDebugFlagWritesSharedConfig` pins the CLI flag binding.
- `TestMockProbeEventCommsFitKernelLimit` runs every dry-run mock and fails
  if an emitted comm is longer than 15 bytes or if `--comm <that exact
  comm>` does not select the mock's own events.
- `TestValidateCommLimitCountsBytesNotCharacters` accepts a 15-byte
  multibyte comm, rejects a 16-byte one, and requires the error to mention
  bytes.
- Eight mutations reverted one guard each (debug gate, debug always off,
  dropped comm field, removed pipeline line, 15 -> 16 limit, message back to
  characters, both 17-byte fixtures) and all eight were killed.
- New diagram pairs: knob-audit, debug-pipeline-tap, mock-comm-ruler,
  comm-parity-chain, comm-bytes-vs-chars, guard-mutation-matrix.

## 0.14.28

### Fixed
- `--pid` above 4294967295 wrapped silently. The flag is parsed as `uint64`,
  but `ebpfutil.ApplyProcessFilter` stores it in the kernel's u32
  `filter_cfg` field: `--pid 4294967296` became `0`, which the kernel reads
  as "any process" (filter silently off), while the mock side
  (`facade.MatchProcess`, full 64-bit compare) matched nothing - the same
  flag produced opposite failures on the two surfaces. `config.Validate` now
  rejects pids above `math.MaxUint32` before a probe is constructed or
  `--output-file` is opened; `ApplyProcessFilter` re-checks the range as
  defense in depth.
- `hello` accepted `--pid`/`--comm` (`addOutputFlags` registers both on every
  probe command) but its `Configure` was a no-op, so `hello --pid 123` traced
  every execve on the system. hello's eBPF object has no `filter_cfg` map, so
  a new platform-neutral `peerFilter` applies the shared
  `facade.MatchProcess` rule in userspace, between parsing the ringbuf record
  and sending on `Events()`. Applying a configuration without a process
  selection now clears a previously stored selection instead of keeping it.

### Changed
- Tests: `TestValidateRejectsPidAboveUint32`,
  `TestValidateAcceptsPidAtUint32Boundary`,
  `TestPeerFilterSetReadsProcessSelection`,
  `TestPeerFilterMatchesProcessRule`. Seven mutation checks (removed range
  check, boundary off-by-one, filter accepts all, ignores comm, ignores pid,
  stale selection kept, selection never recorded) each fail a test.
- Six new SVG diagram pairs under `docs/diagrams/` (English here, Chinese on
  the Gitee mirror): `pid-truncation-audit`, `pid-guard-boundary`,
  `hello-silent-flags`, `hello-userspace-filter`, `filter-surface-parity`,
  `seam-audit-map`.

## 0.14.27

### Fixed
- `gotls --dry-run` silently ignored `--pid` and `--comm`. Its `Configure`
  method was empty and passed a `nil` match predicate to `facade.Generator.Run`,
  so every synthetic Go TLS event bypassed the process filter that the other
  five mocks and the kernel `skip_event` path apply. `gotls` now reads
  `facade.ProcessFilter` through a local alias and filters samples with
  `facade.MatchProcess`, restoring the dry-run parity contract documented in
  `docs/ARCHITECTURE.md` without importing `internal/config`.

### Changed
- Added `TestRegisteredMockProbesHonorProcessFilter` in
  `internal/runtime/probe_contract_test.go`: a pid-mismatch case, a
  comm-mismatch case and an unfiltered control for all six dry-run mocks.
  It failed on `gotls` before the fix and passes now; four mutation checks
  confirm it catches missing filter storage, a missing predicate, and either
  predicate clause.
- Documented the two-surface filter invariant and added four new SVG diagrams
  under `docs/diagrams/`, linked from `README.md` and `docs/ARCHITECTURE.md`.

## 0.14.26

### Fixed
- `gotls` bound its `--dry-run` flag to a private `gotlsDryRun` global instead of
  the shared `probeCfg.CommonConfig` that every other probe command uses. As a
  result `dry-run: true` in a YAML config file (applied by `PersistentPreRunE`
  into `probeCfg.DryRun`) never reached `runGoTLS`, which rejected the run with
  "real eBPF capture is not implemented yet (Phase 5); use --dry-run". `gotls`
  now binds `--dry-run` to `&probeCfg.DryRun` and reads the same field, so the
  flag > config file > default precedence holds uniformly across all commands.

### Changed
- Added `cli/cmd/config_test.go` with three regression tests: a flag-binding
  seam check across every probe command, a YAML `dry-run: true` check on
  `loadConfigFile` for all seven commands, and an end-to-end `runGoTLS` check.
  Mutation checks verify that reintroducing a private flag variable, skipping
  `File.Apply` for `gotls`, or reading an unwritten bool fails the guards.
- Documented the single-config-source-of-truth contract in
  `docs/ARCHITECTURE.md` and added four new SVG diagrams under
  `docs/diagrams/`.

## 0.14.25

### Fixed
- The 0.14.24 lesson stayed local to `hello`. The audit for this round asked
  hello's post-fix contract questions of the five remaining kernel probes
  (bash, zsh, tls, mysql, redis) and every one failed the same three cells:
  their `Stop` only cancelled a context while the reader stayed parked in
  `ringbuf.Read` (which does not observe context cancellation), so `Stop`
  returned before the reader exited and `IsRunning` stayed true until the
  next packet happened to arrive; nothing ever closed `Events()`, unlike
  every mock probe; and the `running` flag was a plain bool written by the
  reader goroutine and read by `IsRunning` - a data race the race detector
  flags.
- Rollback leaks in `Start`: when `ringbuf.NewReader` failed, bash, zsh and
  tls closed the eBPF collection but left the already-attached uprobe/tracepoint
  links attached. The runner's deferred `Close` bounded the leak, but a
  failed `Start` now releases everything it attached itself.

### Changed
- hello's package-local `runState` was promoted to the shared
  `internal/probe/facade.RunState` and all six kernel probes now run their
  reader goroutine through it: `Begin` arms the handshake, the reader defers
  `Finish` (closing `Events()` exactly once), and `Stop` cancels, runs an
  unblock hook (`rd.Close()`, waking the parked read) and waits for `done`,
  which closes last. One tested implementation now serves bash, zsh, tls,
  mysql, redis and hello; the five hand-written copies are gone. `IsRunning`
  reads the mutex-guarded flag instead of a raced bool.
- Mutation checks moved with the code: the six `RunState` tests in the facade
  package kill the guard mutations (skip the wait, skip the unblock hook,
  skip the nil-cancel guard, skip the channel close, skip the flag flips)
  on every OS, so the kernel plumbing of all six probes is regression-tested
  on Windows, not just compiled with `GOOS=linux`.

## 0.14.24

### Fixed
- Every `register.go` dropped the error from `factory.RegisterProbe`
  (`_ =`), and `init()` cannot return one: a duplicate probe type - usually a
  copy-pasted register.go - silently vanished from the registry, `list` hid
  it, and its command silently built a different probe's constructor. The new
  `factory.MustRegister` panics on failure and all seven probe packages call
  it: a broken registry now kills the process at start, before any capture.
- `hello`, the kernel-only probe, still hand-wrote its lifecycle and the copy
  had drifted from the facade like the mock copies did before 0.14.23:
  `Stop` only cancelled and returned while `ringbuf.Read` stayed parked (it
  does not observe context cancellation, so on a quiet machine `IsRunning`
  could stay true indefinitely), `Close` released the link and collection
  under a live reader, and nothing ever closed `Events()`. hello now uses the
  shared facade: one `facade.Spec` plus a small per-platform `Impl`
  (`kernelImpl` on Linux, a stub elsewhere) inherit the explicit state
  machine, the fresh per-run channel, a synchronous `Stop` and a `Close` that
  stops the run.

### Changed
- New `internal/probe/hello/runstate.go`: the cancel-then-wait exit
  handshake for hello's reader goroutine, with the one ingredient a kernel
  reader needs and a mock generator does not - an unblock hook
  (`rd.Close()`) that wakes a `Read` parked inside the kernel. `done` closes
  last, so a waiting `Stop` always observes a fully stopped reader, and
  `Events()` closes exactly once per run. The file is platform neutral: its
  five tests run on every OS, so the kernel plumbing gets real mutation
  checks. `probe_linux.go`/`probe_other.go` (216 lines of hand-written
  lifecycle) were replaced by `probe.go`, `impl_linux.go`, `impl_other.go`
  and `runstate.go`.
- Error policy completed: programmer errors (duplicate registration, nil
  constructor) surface as a panic at process start, runtime errors return to
  the caller, cleanup errors are joined. `init()` was the last stage without
  a policy.

### Tests
- `TestMustRegisterAcceptsNewProbe`, `TestMustRegisterPanicsOnDuplicate`,
  `TestMustRegisterPanicsOnNilConstructor` (internal/factory); in
  `internal/probe/hello`: `TestRunStateStopWaitsForReaderExit`,
  `TestRunStateStopUnblocksParkedReader`, `TestRunStateStopTimesOutWithoutUnblock`,
  `TestRunStateStopIsNoopAndIdempotent`, `TestRunStateBeginAfterStopStartsFreshRun`.
  Mutation check: 6 guards reverted one at a time; each reverted build failed
  its matching test.
- Six new English SVG diagrams in `docs/diagrams/`: registry-fail-fast,
  error-surfacing-layers, hello-contract-audit, hello-joins-facade,
  kernel-stop-handshake, contract-matrix-complete; README and
  `docs/ARCHITECTURE.md` link them.

## 0.14.23

### Fixed
- The six dry-run mocks each carried their own copy of the same run loop, and
  the copies had drifted: only `gotls` guarded its cancel func with a mutex,
  only `gotls` made `Close` stop the run, and none of them made `Stop` wait
  for the generator goroutine. `Stop` now cancels, waits for the loop to exit
  and only then returns: `IsRunning()` is false, `Events()` is closed and no
  goroutine is left. `Close` also stops a running generator. `bash`, `zsh`,
  `tls`, `mysql` and `redis` inherit both guarantees.
- `facade.Probe.Close` called `Impl.Close` straight away: on a running probe
  the generator kept sending into `Events()` after its implementation was
  released (with eBPF objects: reading closed maps), and a second `Close`
  called `Impl.Close` again. `Close` now stops a running probe first (cancel
  the run context, `Impl.Stop`), joins stop and close errors, releases the
  `Impl` exactly once and makes a second `Close` a no-op.
- `facade.Probe` tracked its lifecycle with two booleans (`impl`, `started`),
  so `Start` after `Stop` reported "already started" and `Start` after
  `Close` called into a released `Impl`. The lifecycle is now an explicit
  state machine (`New`, `Ready`, `Running`, `Stopped`, `Closed`); each illegal
  `Start` names the actual state, and `IsRunning()` is true only in
  `Running`.
- `facade.Probe.Initialize` panicked with a nil-pointer dereference when
  `NewImpl` returned nil; it now returns `<name> probe: NewImpl returned nil`.

### Changed
- New `internal/probe/facade/generator.go` (128 lines): `Generator` owns the
  mock run machinery once - run-once guard, ticker pacing, process filter via
  `MatchProcess` (exact pid, comm prefix), context-aware send, closing
  `Events()` exactly once, and the cancel-then-wait-`done` stop handshake.
  Each mock file now only declares its script (`[]facade.Sample`, interval,
  optional match). The six mocks shrank from 580 to 382 lines in total
  (`bash` 107 -> 64); `facade.go` grew from 189 to 239 lines for the state
  machine.

### Tests
- `TestRegisteredProbesStopIsSynchronous` and
  `TestRegisteredProbesCloseStopsRunningGenerator` (both 6 mock probes),
  `TestCloseStopsRunningProbeBeforeReleasingImpl`,
  `TestCloseIsIdempotentAndReleasesImplOnce`,
  `TestStartAfterStopOrCloseNamesTheState`,
  `TestInitializeRejectsNilImplementation`,
  `TestCloseOnRunningProbeJoinsStopAndCloseErrors`, and in
  `internal/probe/facade/generator_test.go`:
  `TestGeneratorStopWaitsForLoopToExit`,
  `TestGeneratorClosesChannelWhenScriptEnds`,
  `TestGeneratorFilterSkipsSamples`, `TestGeneratorRejectsInvalidRuns`,
  `TestGeneratorZeroValue`.
- Mutation check: 7 guards reverted one at a time; each reverted build failed
  its matching test.
- Six new English SVG diagrams in `docs/diagrams/`: mock-drift-audit,
  stop-handshake, close-stops-run, probe-state-machine, mock-generator-seam,
  contract-matrix; README and `docs/ARCHITECTURE.md` link them.

## 0.14.22

### Fixed
- `CSVEncoder` silently dropped fields that were not in the header frozen by
  the first event, and a field named `time`, `type` or `source` shadowed the
  built-in column of that name (duplicate header, probe value lost). `Encode`
  now returns an error naming the unknown field or collision and points at
  `--output json`; a missing field is still allowed as an empty cell.
- `events.NewDispatcher` accepted a nil encoder (and nil writers in the
  slice) and panicked on the first event; the constructor now returns an
  error instead.
- `internal/probe/facade`: the cancel handle stored in `Initialize` was
  created from a discarded context, so `Stop` never cancelled the run context
  handed to `Impl.Start` (it only worked because each mock cancelled its own
  context). `Start` now links the run context to both the caller's context
  and the probe context via `context.AfterFunc`; `Stop` cancels that chain,
  and a re-`Initialize` stops and closes the previous `Impl` before replacing
  it.
- The non-Linux `hello` stub called `cfg.Validate()` on a nil configuration
  and panicked, unlike the Linux probe and every other probe; it now returns
  `hello probe: configuration must not be nil`.

### Changed
- `gotls` migrated onto the shared `internal/probe/facade`: its 145-line
  hand-written `Probe` struct became a 28-line `facade.Spec` plus a 91-line
  `mockImpl` in `mock.go`. Six probes now share one lifecycle; `hello` stays
  standalone because it is kernel-only with no mock path.
- `internal/probe/facade/facade.go` grew to 189 lines carrying the context
  ownership guarantee.

### Tests
- `TestStopCancelsRunContextPassedToImpl` (stub whose `Stop` ignores context),
  `TestReInitializeReleasesPreviousImplAndRun`,
  `TestCSVEncoderRejectsFieldAddedAfterHeader`,
  `TestCSVEncoderRejectsReservedFieldNames`,
  `TestCSVEncoderRejectsEmptyFieldName`, `TestCSVEncoderAllowsMissingField`,
  `TestNewDispatcherRejectsNilDependencies`,
  `TestRegisteredProbesRejectNilConfig` (all 7 probes),
  `TestProbeCloseStopsGenerator`.
- Mutation check: reverted all six guards one at a time; each reverted build
  failed its matching test.
- Five new English SVG diagrams in `docs/diagrams/`: dead-cancel-handle,
  csv-schema-freeze, nil-at-the-boundary, last-copy-retires,
  share-or-standalone; README and `docs/ARCHITECTURE.md` link them.

## 0.14.21

### Fixed
- `events.Dispatcher` logged writer `Write` errors to stderr and kept looping,
  so a full disk or closed output file lost every later event while `Run`
  returned nil and the CLI exited 0. The first write error now stops the run
  and is returned; `Close` errors from every writer are joined into the same
  result with `errors.Join` (all writers are still closed even if one fails).
  The dispatcher no longer writes to `os.Stderr` itself.
- `runtime.Runner` discarded probe `Stop` and `Close` errors with `_ =`, so a
  failed detach on an otherwise clean run still exited 0. Cleanup errors (and a
  late output-file close error) are now joined with the primary error.
- `runtime.Runner` opened `--output-file` before `probe.Initialize`; a failed
  initialization left an empty file behind. Writers now open after a
  successful `Initialize` and before `Start`.
- `Runner.Run` panicked on a nil receiver or nil `Cfg` (it is a library type);
  it now returns `runtime: Runner.Cfg must not be nil`.

### Changed
- Extracted the probe lifecycle shared by `bash`, `zsh`, `tls`, `mysql` and
  `redis` into `internal/probe/facade`. The five packages held copied
  facades (586 lines) that had already drifted (tls buffer 256 vs 128, mutex
  in only three copies). Each probe now declares a ~27-line `facade.Spec`
  (`Name`, `Buffer`, `NewImpl(dryRun)`) and keeps only its Event, mock/eBPF
  implementations and registration.
- `internal/archtest` now distinguishes a probe module from the shared facade
  package: probe modules may import `internal/probe/facade`, rule 3's
  whitelist covers every package under `internal/probe/` (including the facade
  itself), and `factory` stays reachable only from cli, runtime and probe
  modules.
- Six new English SVG diagrams in `docs/diagrams/`: audit-lenses,
  silent-error-pipeline, resource-order, facade-extraction, copy-drift,
  fitness-rule-update; README and `docs/ARCHITECTURE.md` link them.

### Tests
- Dispatcher: write error is returned and stops the run at the first failure;
  close errors are joined; write + close failures are both reported.
- Runner: failed `Initialize` creates no output file; `Stop`/`Close` errors are
  returned; nil `Cfg`/nil runner rejected instead of panicking.
- Facade: spec validation and full lifecycle; existing runtime contract tests
  keep covering all seven registered probes.
- Mutation check: all seven new guards were reverted one at a time and each
  reverted build failed its matching test.

## 0.14.20

### Fixed
- `config.CommonConfig.Validate` accepted a negative `--max-events`. The value
  reached `events.Limit`, where `n <= 0` disables the limit, so
  `--max-events=-1` silently captured forever instead of failing. Validation
  now rejects negative limits with an explicit error (`0` still means
  unlimited).
- `config.CommonConfig.Validate` is re-entrant and may run on the same struct
  more than once (`Runner.Run` validates on every run and probes validate again
  in `Initialize`). Clearing `Filter` left the previously compiled `FilterRe`
  in place, so a reused config kept filtering with a pattern it no longer
  contained, and a failed recompilation also left the stale regexp behind.
  `FilterRe` is now rebuilt from scratch on every call.
- `config.LoadFile` rejected an empty or comment-only YAML file with a raw
  `EOF` error even though it simply means "no overrides", and silently ignored
  every YAML document after the first, dropping half of a multi-document file.
  Empty/comment-only files now load as an empty `File`; a second non-empty
  document is rejected; a trailing `---` marker stays valid.
- `runtime.Runner.Run` panicked with a nil-pointer dereference when `Log` was
  nil, although `Runner` is documented as embeddable without the CLI (tests,
  an HTTP control plane). A nil `Log` now falls back to `io.Discard`.

### Changed
- `factory.SupportedProbes` now returns probe type names sorted
  lexicographically. Go randomizes map iteration, so `ecapture-study list` and
  the "unknown probe type" error message listed the same probes in a different
  order on every run.

### Verified
- New failing-before/passing-after tests: `TestValidateRejectsNegativeMaxEvents`,
  `TestValidateClearsStaleFilterRegexpOnReuse`,
  `TestValidateRejectsInvalidFilterAfterReuse`, `TestLoadFileAcceptsEmptyFile`,
  `TestLoadFileRejectsSecondDocument`, `TestLoadFileAcceptsTrailingDocumentMarker`,
  `TestRunnerToleratesNilLog` (panicked before), `TestSupportedProbesAreSorted`
  (map-order flake before) and `TestValidateAcceptsNonNegativeMaxEvents`.
- Mutation-tested every guard: reverting each fix individually makes its test
  fail (negative limit, stale regexp, unsorted registry, nil `Log`).
- Windows and `GOOS=linux`: build, vet, all tests, golangci-lint (0 issues).

## 0.14.19

### Added
- `docs/diagrams/` — five self-contained SVG diagrams that make the architecture
  readable without any rendering toolchain: `layers.svg` (five layers and the
  downward-only dependency rule), `probe-registration.svg` (inversion of
  control vs. a factory that imports every probe), `run-lifecycle.svg` (six
  steps of one run with cleanup ownership), `dataflow.svg` (kernel event to
  encoder/writer), and `quality-gates.svg` (the CI gates every change passes).
- `docs/ARCHITECTURE.md` now opens with a diagram index table; `README.md`
  links the same set.

## 0.14.18

### Fixed
- `output.PcapngEncoder` wrote one IPv4/TCP frame per event regardless of
  payload size. Plaintext events larger than 65495 bytes overflowed the 16-bit
  IPv4 total length field (for example a 131152-byte packet claimed length 80),
  producing malformed frames that Wireshark cannot parse or reassemble, and
  also overflowed the TCP pseudo-header length. `Encode` now splits oversized
  payloads into consecutive frames capped at 65495 bytes each, with contiguous
  per-direction TCP sequence numbers so follow-stream still reassembles the
  complete plaintext.

### Verified
- Added `TestPcapngSplitsOversizedPayloadIntoValidFrames` in
  `internal/output/pcapng_test.go`: checks EPB framing, IPv4 total length,
  IPv4 and TCP checksums, contiguous sequence numbers, reassembled payload,
  and sequence continuation on the next event. It failed before the fix with
  `IPv4 total length = 80, packet size = 131152` and passes after it.
- Updated `docs/ARCHITECTURE.md` with the per-frame payload cap and sequence
  continuity contract.
- Windows and `GOOS=linux`: build, vet, all tests, golangci-lint (0 issues).

## 0.14.17

### Fixed
- Reusing a probe instance for a second run panicked with `send on closed
  channel` / `close of closed channel`: every probe created its `Events()`
  channel once in `NewProbe`, and the generator closed it when the first run
  ended, contradicting the documented instance-reuse contract. `Initialize`
  now allocates a fresh channel per run for `bash`, `zsh`, `tls`, `mysql`,
  `redis` and `gotls`; `gotls` also passes the channel into its generator by
  value so an exiting goroutine can never close the next run's channel.
- The five facade probes (`bash`, `zsh`, `tls`, `mysql`, `redis`) accepted a
  second `Start` without re-initialization, spawning a second generator that
  closed the shared channel again; they now reject it with an error like
  `gotls` already did.

### Verified
- Added `TestRegisteredProbesCanBeReusedAcrossRuns` in
  `internal/runtime/probe_contract_test.go`: two full Initialize/Start/
  receive/Stop/drain cycles per probe plus a double-Start assertion. It failed
  before the fix with `panic: send on closed channel` / `close of closed
  channel` and passes after it.
- Updated `docs/ARCHITECTURE.md` with the per-run channel and single-Start
  rules.
- Windows and `GOOS=linux`: build, vet, all tests, golangci-lint (0 issues).

## 0.14.16

### Fixed
- `redis.DecodeRESP` preallocated its argument slice using the array count
  read directly from captured bytes. A truncated or corrupt capture with a
  huge declared count (for example `*99999999999`) could crash the whole
  capture process with an out-of-memory fatal error. Preallocation is now
  bounded by the available payload (smallest bulk argument is 6 bytes) and a
  64-element cap; the parser still grows the slice for legitimate large
  commands and keeps every complete element parsed so far.

### Verified
- Added `TestDecodeRESPBoundsPreallocationOnHugeCount` (failed before the fix
  with `fatal error: out of memory`) and
  `TestDecodeRESPMoreArgumentsThanPreallocCap` in
  `internal/probe/redis/event_test.go`.
- Updated `docs/ARCHITECTURE.md` with the untrusted-capture-bytes decoder
  contract.
- Windows and `GOOS=linux`: build, vet, all tests, golangci-lint (0 issues).

## 0.14.15

### Fixed
- `internal/probe/gotls` emitted events that satisfied only `domain.Event`,
  despite `docs/gotls-design.md` requiring `domain.StreamChunk` so pcapng
  export works without probe-specific logic. As a result, `--output pcapng`
  with `gotls --dry-run` wrapped the human-readable `String()` header into
  each IPv4/TCP frame instead of the captured plaintext, and could not mark
  inbound records. `gotls.Event` now implements `Payload()` and `Direction()`
  with a compile-time `domain.StreamChunk` assertion, and the mock generator
  tags each sample with its direction. Structured output also includes
  `direction`, matching the OpenSSL `tls` probe.

### Verified
- Added `TestGoTLSEventsHonorStreamChunkContract` in
  `internal/runtime/probe_contract_test.go`, asserting payload bytes,
  direction, and exact pcapng TCP payload for all three mock records. It
  failed before the fix (`*gotls.Event does not implement domain.StreamChunk`)
  and passes after it.
- Updated `docs/ARCHITECTURE.md` and `docs/gotls-design.md` to document the
  `StreamChunk` contract for plaintext probes.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`, `go vet ./...`, and golangci-lint (0 issues).

## 0.14.14

### Fixed
- The five facade probes (`bash`, `zsh`, `tls`, `mysql`, `redis`) panicked on
  `Stop` or `Close` before `Initialize` (or after a failed `Initialize`),
  because they dereferenced a nil `cancel` function or a nil `impl` interface.
  `Start` already guarded that state; cleanup now does too. Re-initialization
  also cancels the previous probe context instead of leaking it, matching the
  `gotls` facade.
- Clarified the `domain.Probe` interface comments and `docs/ARCHITECTURE.md`
  so the uninitialized-lifecycle invariant applies to every registered probe.

### Verified
- Added `TestRegisteredProbesHonorUninitializedLifecycle` in
  `internal/runtime/probe_contract_test.go`, covering all seven production
  probes across uninitialized `Start`/`Stop`/`Close`/`IsRunning`, failed
  `Initialize`, and re-initialization. It failed with a nil-pointer panic
  before the fix and passes after it.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`, `go vet ./...`, and golangci-lint (0 issues).

## 0.14.13

### Fixed
- `internal/probe/gotls` was the only event generator whose channel send did
  not select on the probe context. If the consumer stopped reading (for
  example after `--max-events` or an encoder error) while the channel was full,
  `mockLoop` blocked forever on the send and ignored `Stop`, leaking the
  goroutine. Its facade also panicked when `Start`, `Stop`, or `Close` was
  called before `Initialize`, and a second `Start` could spawn two generators
  that both closed `Events()`.
- The generator now derives its run context from both the `Initialize` and
  `Start` contexts, sends select on cancellation, closes `Events()` on every
  exit, and guards `Start`/`Stop`/`Close`/`IsRunning` against uninitialized or
  repeated starts.

### Verified
- Added `TestMockLoopStopsOnCancelWithFullChannel` and
  `TestProbeLifecycleGuards` in `internal/probe/gotls/probe_test.go`; both
  failed before the fix and pass after it.
- Documented the single-use generator and uninitialized-facade contract in
  `docs/ARCHITECTURE.md`.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...` and `GOOS=linux go vet ./...`.

## 0.14.12

### Fixed
- `internal/output/pcapng.go` left the TCP checksum field of every synthesized
  IPv4/TCP frame at zero. Wireshark marks such frames as invalid, which can
  prevent TCP stream reassembly of the captured plaintext. The encoder now
  computes the RFC 793 TCP checksum over the IPv4 pseudo-header and the TCP
  segment, reusing the RFC 1071 one's-complement sum helper shared with the
  IPv4 header checksum.

### Verified
- Added `TestPcapngTCPChecksumIsValid` for both directions, asserting the
  checksum verification property for the IPv4 header and the TCP
  pseudo-header; it failed before the fix and passes after it.
- Documented the pcapng frame checksum contract in `docs/ARCHITECTURE.md`.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.11

### Fixed
- All five dry-run mock generators (`bash`, `zsh`, `tls`, `mysql`, `redis`)
  used unconditional sends to `Events()` and a plain `bool` for `running`.
  When a dispatcher error or `--max-events` stopped reading while the channel
  was full, the producer goroutine stayed blocked forever and `IsRunning()`
  remained true; concurrent reads of `running` were also a data race. Sends now
  select on the probe context, `running` is an `atomic.Bool`, and the derived
  context is cancelled when the generator exits.

### Verified
- Added `TestMockProducerStopsOnCancelWithFullChannel`, which failed before the
  fix (generator stuck on a blocked send) and passes after it.
- Documented the producer-side channel ownership contract in
  `docs/ARCHITECTURE.md`.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.10

### Fixed
- `redis.DecodeRESP` split captured RESP frames on CRLF instead of honoring
  each bulk string's `$<len>` prefix. Values containing CRLF or RESP-looking
  bytes, and empty `$0` arguments, corrupted the decoded command, and
  malformed frames could yield a partial render. The decoder now walks
  length-prefixed bulk strings, keeps the complete elements of truncated
  captures, and falls back to printable raw text when framing is malformed.
  Redis mock fixtures with wrong bulk lengths were corrected.

### Verified
- Extended `TestDecodeRESP` with CRLF-bearing values, RESP-looking values,
  empty bulk strings, truncated arrays, and non-bulk framing; the new cases
  failed before the fix and pass after it.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.9

### Fixed
- `internal/runtime.Runner.Run` opened `--output-file` before validating the
  configuration and never closed that writer on early error paths (for example
  an invalid `--comm`/`--filter` or a failed `Start`). Config validation now
  runs before any resource is created, and the file writer is deferred right
  after it is opened, so a failed run neither leaves an empty file behind nor
  leaks the file handle. `output.FileWriter.Close` is now idempotent because
  both the dispatcher and the runner may close the same writer.

### Verified
- New `TestRunnerValidatesConfigBeforeCreatingResources`,
  `TestRunnerClosesOutputFileWhenStartFails`, and
  `TestFileWriterCloseIsIdempotent` all failed before the fix and pass after it.
- `docs/ARCHITECTURE.md` documents the resource-ownership contract.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.8

### Fixed
- `internal/runtime.Runner` only registered probe cleanup after `Start`
  succeeded. A probe that initialized successfully but failed to start left
  whatever `Initialize` acquired (loaded eBPF objects, opened maps) unreleased.
  `Close` is now deferred immediately after a successful `Initialize`, so it
  runs on every later exit; `Stop` remains deferred only after a successful
  `Start` and runs before `Close` via LIFO defer order.

### Verified
- New `TestRunnerClosesProbeWhenStartFails` uses a probe whose `Start` fails;
  it failed before the fix (`probe.Close was not called`) and passes after it.
  The existing dispatcher-error test still confirms `Stop` then `Close`.
- `docs/ARCHITECTURE.md` documents the phase-to-cleanup contract.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.7

### Fixed
- `internal/output.PcapngEncoder` stored Enhanced Packet Block timestamps as
  `seconds << 32 | microseconds`, but pcapng's default resolution (no
  `if_tsresol` option) is microseconds: the two words are the high and low
  halves of one 64-bit count since the epoch. Wireshark therefore displayed
  packets near 1970. Timestamps now use `time.Time.UnixMicro` split into
  high/low words, with pre-epoch values clamped to zero because the format
  field is unsigned.

### Verified
- New `TestPcapngTimestampUsesMicroseconds` parses the EPB words and checks
  the exact microsecond count; it failed before the fix and passes after it.
- `docs/ARCHITECTURE.md` documents the pcapng timestamp contract.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.6

### Added
- `archtest`: the domain layer is now guarded against third-party imports, not
  just project-internal ones. `TestDomainUsesOnlyStandardLibrary` fails CI if
  `internal/domain` starts depending on an implementation library, keeping the
  contract layer portable for mocks, the CLI, and future probes.
- `TestIsExternalImport` checks the classifier used by that rule, so a mistake
  in stdlib-vs-module detection cannot silently disable the guard.
- `docs/ARCHITECTURE.md`: documents the stdlib-only domain rule in both the
  module map rationale and the executable-rules list.

### Verified
- Mutation-tested the new rule: a temporary blank import of `github.com/cilium/ebpf`
  in `internal/domain` made the test fail with the offending import; reverting
  restored a green build.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.5

### Fixed
- `events.Limit` forwarded events from a goroutine that could stay blocked
  forever on an unbuffered send when the consumer stopped early (a dispatcher
  error, a signal, or an abandoned channel). It now selects on a context, and
  `runtime.Runner` cancels that context on every exit path, so a failed run
  no longer leaks one goroutine per capture.

### Verified
- New `internal/events` test: cancellation releases a forwarder already
  blocked on its send; new `internal/runtime` test: the runner cancels the
  context it passes to the probe before returning.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.4

### Changed
- Repository license changed from Apache 2.0 to **all rights reserved for now**,
  with the final license to be decided as the project evolves. The Apache 2.0
  `LICENSE` file was removed; README, CLI help, source headers, and the analysis
  page now state the new status consistently and invite feedback via issues.
- Upstream eCapture is still credited as the architecture reference, with an
  explicit note that no upstream source code was copied. The eBPF
  `SEC("license")` declarations are unchanged: they are kernel requirements,
  not a repository license.

## 0.14.3

### Fixed
- `internal/runtime.Runner.Run` returned early when the dispatcher failed,
  skipping `probe.Stop` and `probe.Close`. A started probe now releases its
  resources on every exit path, so a failed capture cannot leave eBPF programs
  or ringbuf readers attached.
- `cli/cmd/root.go` still reported version 0.14.0 while the changelog had
  reached 0.14.2; the version string now tracks the current patch version.

### Verified
- New regression test in `internal/runtime/runner_test.go`: a probe whose event
  fails JSON encoding is still stopped and closed. The test failed before the
  fix and passes after it.
- Windows: build, vet, all tests, golangci-lint (0 issues); cross-build
  `GOOS=linux go build ./...`.

## 0.14.2

### Added
- `internal/ebpfcheck/objects_linux_test.go`: Linux-only contract test that
  parses each compiled `.o` with cilium/ebpf and asserts every program/map
  name used by the Go probes exists. Turns C/Go name drift (previously a
  runtime "program not found") into a test failure on CI. Skips when no
  objects are built, so Windows development stays green.

### Verified
- Objects compiled in WSL2 were parsed locally: all 6 objects valid, all 13
  program names and the `events`/`filter_cfg` maps match the Go lookup table;
  the new test passed against them.

## 0.14.1

### Added
- `docs/gotls-design.md`: architecture design for the last mock-only probe —
  which `crypto/tls` boundary to hook, Go internal ABI vs the C ABI used by
  the OpenSSL `tls` probe, ELF symbol + ASLR address resolution in
  `internal/ebpfutil`, data path, config additions, test strategy, and risks.
  Design first, code later.
- golangci-lint v2 in CI (`.golangci.yml`, pinned v2.16.0) with `errcheck`,
  `staticcheck`, `unused`, `misspell`, `goformat`, plus the standard set.
  Architecture rules remain in `internal/archtest`; lint guards code quality.
- `.gitattributes`: force LF for Go sources so Windows checkouts cannot
  produce phantom diffs or gofmt complaints that Linux CI never sees.

### Fixed
- `internal/archtest` passed on Windows but failed Linux CI: `bpf_linux.go`
  files (and their `internal/ebpfutil` imports) are hidden by build
  constraints outside Linux. The check now always inspects the GOOS=linux
  dependency graph on every platform, and rule 3 whitelists `ebpfutil`.
- Removed unused `sync.Mutex` fields from the bash and zsh probe facades
  (found by the new linter).

### Verified
- Windows: build, vet, all tests, gofmt, golangci-lint (0 issues).
- Cross-build: `GOOS=linux go build ./...` succeeds.
- CI run for the archtest fix: success.

## 0.14.0

### Added
- `docs/ARCHITECTURE.md`: the full module map, mermaid diagrams for data flow
  and lifecycle, the dependency rules, a step-by-step "add a new probe" guide,
  and a "how to debug" section. Architecture understanding is the point of
  this study project; the document is the map.
- `internal/archtest`: architecture conformance tests ("fitness functions")
  that fail the build when a module boundary is crossed — domain stays the
  bottom layer, probes stay isolated, dependencies only point downward, the
  CLI layer stays thin, and the factory is touched only at registration
  points. Rules that live in a document rot; rules that fail CI are kept.

### Verified
- Mutation-tested the guard: injecting a forbidden `probe -> output` import
  fails the corresponding rule with a message naming the offending import;
  reverting restores a green build.

## 0.13.0

### Added
- Kernel-side `--pid`/`--comm` filtering for the `bash` and `zsh` probes
  (`filter_cfg` array map + `skip_event()`), matching tls/redis/mysql so every
  uprobe module drops non-matching events before the ringbuf.

### Changed
- Mock probes honor `--pid`/`--comm` with the same rule as the kernel
  (exact pid, comm prefix), so `--dry-run` behaves like a real capture.
- Mock events report comm without the executable path (`bash`, `zsh`),
  matching what `bpf_get_current_comm` reports in real captures.

### Verified
- WSL2: real bash capture with `--comm bash` (2/2 commands), zero events with
  `--comm zsh` while bash traffic flowed; real zsh capture via `zleentry`
  auto-stopped at `--max-events 1`.

## 0.12.0

### Added
- `zsh` probe: captures interactive zsh commands via a uretprobe on ZLE's
  `zleentry` (zsh does not use readline; the ZLE entry point's return value is
  the finished line). Mock mode with `--dry-run`, verified on Windows.
- `scripts/zsh-smoke.sh`.
- Compile-time contract assertions (`var _ domain.Event = (*Event)(nil)`) in
  every probe package, plus `domain.StreamChunk` for the tls event, so a
  method rename on an event breaks the build instead of the output.

## 0.11.1

### Removed
- Compiled eBPF objects (`internal/probe/*/*_bpf.o`) are no longer committed;
  binaries do not belong in Git. Build them with `scripts/build-bpf.sh`
  (CI now installs clang/llvm/libbpf-dev/bpftool and compiles them on every run).

### Changed
- `.gitignore` extended: build outputs, coverage files, capture artifacts
  (`*.pcapng`), editor directories.

## 0.11.0

### Added
- YAML configuration file: `-c/--config <file>` loads probe options from disk.
  Precedence is explicit flag > config file > default; only flags the user did
  not type are filled. Unknown keys are rejected (`KnownFields(true)`).
  Sample file: `ecapture.example.yaml`.

## 0.10.0

### Changed
- Extracted capture orchestration from the CLI into `internal/runtime.Runner`.
  The CLI now only parses flags and owns the signal; the runner can be tested
  and reused without cobra (`internal/runtime/runner_test.go`).
- pcapng now consumes the typed `domain.StreamChunk` contract (`Payload`,
  `Direction`) instead of looking up `"payload"` / `"direction"` strings in
  `Fields()`. The old test that asserted the implicit contract was updated, and
  a fallback case for non-stream events was added.

## 0.9.0

### Added
- `mysql` probe: captures SQL from `mysqld` over the read tracepoints and
  decodes the MySQL wire protocol (`COM_QUERY` text, `COM_PING`, `COM_INIT_DB`,
  `COM_STMT_PREPARE`). Default comm filter `mysqld`, overridable with `--comm`.
- `scripts/mysql-smoke.sh` for dependency-free verification.

## 0.8.0

### Added
- pcapng export (`--output pcapng`): Wireshark-openable capture, one IPv4/TCP
  packet per TLS chunk (link type DLT_RAW, IP checksum, per-direction
  sequence numbers).
- GitHub Actions CI on Linux (build, vet, test) — the only place the
  `//go:build linux` eBPF code is compiled in CI.

### Changed
- Documentation is fully English; no Chinese text remains in the repository.

## 0.7.0

### Added
- Kernel-side process filtering: `--pid` and `--comm` are written into a
  `filter_cfg` array map before the collection loads, so non-matching events
  never reach the ringbuf.
- Per-source statistics on exit (`N events, M filtered out` plus top sources).
- Build tooling: `Makefile` (`bpf`, `build`, `linux`, `release`, `test`, `fmt`,
  `vet`, `clean`) and `scripts/build-bpf.sh`.

## 0.6.0

### Added
- `--max-events N` for scripted/CI runs; `events.Limit` channel helper.

### Changed
- CI reads the Go version from `go.mod` instead of pinning it.

## 0.5.0

### Added
- `redis` probe: RESP decoding over `sys_enter_read`/`sys_exit_read`
  tracepoints, comm-prefix filtered in the kernel.
- Bidirectional TLS: `SSL_read` inbound capture using an entry/exit inflight
  map (return registers are unreliable).
- CSV encoder (`--output csv`) with stable sorted header and RFC 4180 quoting.
- Regex event filtering (`--filter`).

### Fixed
- Mock probes now close their event channel; `--dry-run` previously hung
  because the dispatcher waited on a channel nobody closed.

## 0.4.0

### Added
- Real bash command capture: uretprobe on `/bin/bash:readline`, reading the
  returned `char *` with `bpf_probe_read_user_str`.

## 0.3.0

### Added
- First real eBPF probe (`hello`): tracepoint on `sys_enter_execve`,
  ringbuf events, object embedded with `go:embed`.
- WSL2 setup script (Ubuntu rootfs import, mirror selection, toolchain,
  tracefs persistence).

## 0.2.0

### Added
- Framework core: `internal/domain` contracts, `internal/factory` registry
  with `init()` self-registration, `internal/events` dispatcher, and
  `internal/output` text/JSON encoders with stdout/file writers.
- Mock bash probe (runs on any platform) and `list` command.

## 0.1.0

### Added
- Cobra CLI skeleton mirroring the upstream entrance chain
  (`main.go` → `cli.Start()` → `cmd.Execute()`), with `--help` and `--version`.
