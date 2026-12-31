//go:build linux

package redis

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/ebpfutil"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

//go:embed redis_bpf.o
var bpfObj []byte

// bpfImpl hooks read() with tracepoints and streams RESP payloads.
// The reader goroutine's exit handshake (synchronous Stop, closed Events(),
// race-free IsRunning) lives in the shared facade.RunState: before 0.14.25
// this file cancelled a context and returned, leaving the reader parked in
// ringbuf.Read until the next packet arrived.
type bpfImpl struct {
	run facade.RunState

	coll  *ebpf.Collection
	links []link.Link
	rd    *ringbuf.Reader
	pid   uint64
	comm  string
}

// Configure stores the --pid/--comm filter. comm defaults to "redis" so the
// probe ignores unrelated processes unless the user overrides it.
func (b *bpfImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		b.pid = pf.GetPid()
		b.comm = pf.GetComm()
	}
	if b.comm == "" {
		b.comm = "redis"
	}
}

func (b *bpfImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("redis probe: parse eBPF object: %w", err)
	}
	if err := ebpfutil.ApplyProcessFilter(spec, b.pid, b.comm); err != nil {
		return fmt.Errorf("redis probe: apply process filter: %w", err)
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("redis probe: load into kernel (are you root?): %w", err)
	}
	b.coll = coll

	for _, spec := range []struct{ prog, tp string }{
		{"tracepoint__syscalls__sys_enter_read", "sys_enter_read"},
		{"tracepoint__syscalls__sys_exit_read", "sys_exit_read"},
	} {
		prog, ok := coll.Programs[spec.prog]
		if !ok {
			b.cleanup()
			return fmt.Errorf("redis probe: program %s not found in object", spec.prog)
		}
		l, err := link.Tracepoint("syscalls", spec.tp, prog, nil)
		if err != nil {
			b.cleanup()
			return fmt.Errorf("redis probe: attach tracepoint %s: %w", spec.tp, err)
		}
		b.links = append(b.links, l)
	}

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		b.cleanup()
		return fmt.Errorf("redis probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	// All fallible work is done: from here the reader guarantees finish().
	runCtx := b.run.Begin(ctx)
	go b.readLoop(runCtx, rd, ch)

	fmt.Fprintf(os.Stderr, "[redis] attached tracepoints sys_enter_read/sys_exit_read (comm prefix %q, pid %d)\n", b.comm, b.pid)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer b.run.Finish(ch)
	// struct redis_event { u32 pid; u32 len; char data[256]; }
	const dataOff = 8
	const maxData = 256
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		rec, err := rd.Read()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				fmt.Fprintf(os.Stderr, "[redis] ringbuf read: %v\n", err)
				continue
			}
		}
		if len(rec.RawSample) < dataOff+maxData {
			continue
		}
		pid := binary.LittleEndian.Uint32(rec.RawSample[0:4])
		length := binary.LittleEndian.Uint32(rec.RawSample[4:8])
		if int(length) > maxData {
			length = maxData
		}
		payload := string(rec.RawSample[dataOff : dataOff+int(length)])

		select {
		case ch <- &Event{at: time.Now(), pid: pid, payload: payload}:
		case <-ctx.Done():
			return
		}
	}
}

// Stop cancels the run, closes the reader to unblock a parked ringbuf.Read,
// and waits for the reader to exit: when Stop returns, IsRunning is false
// and Events() is closed. A second Stop is a no-op through the closed done
// channel.
func (b *bpfImpl) Stop(ctx context.Context) error {
	b.run.Stop(func() {
		if b.rd != nil {
			_ = b.rd.Close() // wakes Read; a second Close returns ErrClosed, ignored
		}
	})
	return nil
}

func (b *bpfImpl) cleanup() {
	for _, l := range b.links {
		_ = l.Close()
	}
	b.links = nil
	if b.rd != nil {
		_ = b.rd.Close()
		b.rd = nil
	}
	if b.coll != nil {
		b.coll.Close()
		b.coll = nil
	}
}

func (b *bpfImpl) Close() error {
	b.cleanup()
	return nil
}

func (b *bpfImpl) IsRunning() bool { return b.run.IsRunning() }
