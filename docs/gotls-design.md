# gotls probe: architecture design

Status: **design only** — no eBPF implementation yet. The current
`internal/probe/gotls` is a mock that emits synthetic TLS records through the
same `domain.Probe` / `domain.Event` contracts as every real probe.

This document is deliberately written *before* code. The point of the study
project is to design the shape of a change first, so that implementation is a
mechanical consequence of the design, not a search through tangled code.

## 1. Why this module is different

The existing `tls` probe hooks `libssl` (`SSL_write` / `SSL_read`). SSL lives
in a shared library with stable, exported C ABI symbols. A Go program using
`crypto/tls` does **not** call `libssl`: the TLS implementation is statically
linked into the Go binary. So all the assumptions the `tls` probe relies on
break:

| `tls` (OpenSSL) | `gotls` (Go stdlib) |
|---|---|
| shared `libssl.so`, found in `/proc/<pid>/maps` | code inside the target Go executable |
| exported C symbols, stable names | Go symbol names (`crypto/tls.(*Conn).Write`), mangled form varies by Go version |
| C calling convention: args on stack / fixed registers | Go internal ABI: register-based since Go 1.17, receiver in `AX`, slice ptr in `BX`, len in `CX` |
| `SSL_write` is the plaintext boundary | the equivalent boundary must be chosen inside `crypto/tls` |

Choosing *where* to attach the uprobe is therefore an architecture decision,
not an implementation detail.

## 2. What boundary to hook

The candidate boundaries inside `crypto/tls`, from safest to riskiest:

1. `crypto/tls.(*Conn).Write` — exported method, plaintext `[]byte` in,
   encrypted record out. Stable signature across recent Go versions. Uprobe
   entry gives us `BX` (data pointer) and `CX` (length) for the slice; receiver
   `AX` identifies the connection. This is the recommended first target.
2. `crypto/tls.(*Conn).Read` — exported method, encrypted record in,
   plaintext `[]byte` out. Plaintext is only available on **return**. Requires
   a `uretprobe` plus a per-invocation map keyed by `(pid, goroutine/tid)` to
   carry the output buffer pointer from entry to return, and the returned
   length to know how many bytes are valid.
3. `crypto/tls.(*Conn).writeRecordLocked` — internal, unexported, closer to
   the wire. More fragile across Go versions; only needed if (1) proves to
   miss data.

**Decision:** implement (1) first, add (2) in a second step so the probe
matches the bidirectional behavior of the OpenSSL `tls` probe, then reuse the
`domain.StreamChunk` contract already used by `tls` so pcapng export works
without touching `internal/output`. The `--dry-run` mock already emits
`domain.StreamChunk` events with `Payload()` and `Direction()` (`out`/`in`).

## 3. How to find the uprobe address

The framework must attach to a symbol inside a *running Go binary*, whose
load address is randomized (ASLR). Two pieces of information are needed:

- **File offset** of the symbol in the ELF file.
- **Load base** of that ELF file in the target process.

Plan:

1. Resolve the target: `--pid N` (read `/proc/N/exe`) or `--comm name`
   (scan `/proc/*/comm`, require a unique match — fail loudly on ambiguity).
2. Read `/proc/N/maps`, find the executable mapping of that file, take the
   start address as the load base.
3. Parse the ELF symbol table with the standard library `debug/elf` to find
   `crypto/tls.(*Conn).Write`. Go binaries keep a symbol table unless
   stripped with `-ldflags "-s -w"`; stripped binaries must produce a clear
   error telling the user to rebuild without `-s -w`.
4. uprobe address = load base + symbol file offset (adjusted by the ELF
   program headers, not by section offset — this detail is exactly the kind
   of bug that needs a WSL2 test with a real binary).

Where does this helper live? `internal/ebpfutil` is the existing home for
shared low-level eBPF support and is already whitelisted for probes by
`internal/archtest`. Put symbol/address resolution there (a new file
`elf_linux.go` with a `_other.go` stub), **not** in the probe package. The
probe stays a decoder/orchestrator; address math is a reusable facility.
This keeps rule 3 of the architecture checks intact.

## 4. Data path

```
Go client process
  crypto/tls.(*Conn).Write   <-- uprobe: PT_REGS_PARM2/3 = slice ptr/len
        |
        v  bpf_probe_read_user() into ringbuf
internal/probe/gotls (bpf_linux.go)
        |
        v  decode record -> Event{ pid, comm, dst?, payload, direction="out" }
internal/events.Dispatcher -> --filter -> encoders -> stdout / file / pcapng
```

The userspace part of the probe remains unchanged in shape: `Initialize`
validates config and resolves the symbol; `Start` attaches and starts the
ringbuf reader; `Events()` yields decoded events; `Stop` / `Close` detach.
Nothing in `runtime`, `events`, `output`, `factory`, or `domain` changes.
That is the payoff of the architecture: this milestone is additive.

## 5. Configuration additions

Reuse existing flags first: `--pid`, `--comm`, `--filter`, `--max-events`,
`--output`. Add only what is genuinely new:

- `--gotls-target /path/to/binary` — optional; otherwise resolved from
  `/proc/<pid>/exe`. Needed when the process was started from a deleted
  binary or a wrapper script.

Do **not** add a per-probe config struct that bypasses `domain.Configuration`;
that would create a second configuration path and break the CLI/runtime
separation. Extend `config.CommonConfig` instead, so YAML and flags keep the
same precedence rules.

## 6. Test strategy

1. Keep the current mock as `--dry-run`; it must emit `domain.StreamChunk`
   events so encoder tests exercise the same interface as the real probe.
2. Add unit tests for ELF symbol resolution against a small fixture binary
   built during CI (no kernel needed).
3. WSL2 manual verification: build a tiny Go HTTPS client, run the probe with
   `--comm`, confirm captured plaintext matches the request, then check
   `--pid` rejects unrelated processes.
4. Regression: run the existing `tls` (OpenSSL) probe against `curl` to prove
   the new shared helper in `ebpfutil` did not break it.

## 7. Risks and open questions

- Go 1.17+ internal ABI register assignment must be confirmed against the
  exact Go version used to build the target; this is the highest-risk item.
- Goroutine migration: a goroutine can move between OS threads, so keying the
  bidirectional map by TID is not safe. If step (2) proves unreliable, use a
  completion-based approach or capture only writes.
- Stripped binaries are unsupported in v1; document the error, do not guess
  addresses.
- The mock currently emits fixed sample records; a test should assert it
  honors the same `--pid` / `--comm` filtering as the kernel path (the other
  probes already do this).

## 8. Why this design is the right shape

Every change above lands in one of three places: a new file in
`internal/ebpfutil` (address math), new files in `internal/probe/gotls`
(capture + decode), and one new field in `config.CommonConfig`. The four
contracts in `internal/domain` and the framework packages do not change.
When the design says "four places", implementation can proceed module by
module without asking "where does this go?" — that is the maintainability
the architecture is supposed to buy.
