//go:build linux

// Linux implementation of the hello probe: loads the embedded eBPF object,
// attaches the execve tracepoint and reads the ringbuf. The lifecycle
// (explicit states, fresh channel per run, Close stops the run) is inherited
// from the shared facade; this file owns only the kernel plumbing and its
// reader goroutine, whose exit handshake lives in the shared facade.RunState.
package hello

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

//go:embed hello_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

// kernelImpl is the capture engine behind the hello facade on Linux.
type kernelImpl struct {
	run facade.RunState

	// filter is the --pid/--comm selection applied to each event in
	// userspace, since the hello eBPF object has no filter_cfg map.
	filter peerFilter

	mu     sync.Mutex
	tpLink link.Link
	coll   *ebpf.Collection
	rd     *ringbuf.Reader
}

func newImpl() facade.Impl { return &kernelImpl{} }

// Configure records the --pid/--comm selection. hello's eBPF object carries no
// filter_cfg map, so the kernel cannot drop events for us; readLoop applies
// the shared process rule (facade.MatchProcess) before emitting an event.
// Before this, hello accepted --pid/--comm and silently ignored both.
func (k *kernelImpl) Configure(cfg domain.Configuration) {
	k.filter.set(cfg)
}

// Start loads and attaches the eBPF objects, then spawns the reader. All
// fallible work happens before runState.begin: a Start that fails here
// leaves no run behind, and once begin runs the reader guarantees finish().
func (k *kernelImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("hello probe: parse eBPF object: %w", err)
	}
	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("hello probe: load into kernel (are you root?): %w", err)
	}
	prog, ok := coll.Programs["tracepoint__syscalls__sys_enter_execve"]
	if !ok {
		coll.Close()
		return fmt.Errorf("hello probe: program tracepoint__syscalls__sys_enter_execve not found")
	}
	eventsMap, ok := coll.Maps["events"]
	if !ok {
		coll.Close()
		return fmt.Errorf("hello probe: map events not found")
	}
	l, err := link.Tracepoint("syscalls", "sys_enter_execve", prog, nil)
	if err != nil {
		coll.Close()
		return fmt.Errorf("hello probe: attach tracepoint: %w", err)
	}
	rd, err := ringbuf.NewReader(eventsMap)
	if err != nil {
		_ = l.Close()
		coll.Close()
		return fmt.Errorf("hello probe: ringbuf reader: %w", err)
	}

	k.mu.Lock()
	k.tpLink, k.coll, k.rd = l, coll, rd
	k.mu.Unlock()

	runCtx := k.run.Begin(ctx)
	go k.readLoop(runCtx, ch, rd)
	return nil
}

// readLoop decodes ringbuf records into events until the run context is
// cancelled. rd.Read does not observe cancellation, so Stop's unblock hook
// closes the reader to wake a parked read; the exit handshake in runState
// closes Events() exactly once and releases the waiting Stop last.
func (k *kernelImpl) readLoop(ctx context.Context, ch chan<- domain.Event, rd *ringbuf.Reader) {
	defer k.run.Finish(ch)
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
				fmt.Fprintf(stdErr, "[hello] ringbuf read: %v\n", err)
				continue
			}
		}
		// struct hello_event { u32 pid; char comm[64]; } — little-endian.
		if len(rec.RawSample) < 68 {
			continue
		}
		ev := &Event{
			at:   time.Now(),
			pid:  binary.LittleEndian.Uint32(rec.RawSample[0:4]),
			comm: strings.TrimRight(string(rec.RawSample[4:68]), "\x00"),
		}
		// The kernel object has no filter_cfg map: apply --pid/--comm here.
		if !k.filter.matches(ev.pid, ev.comm) {
			continue
		}
		select {
		case ch <- ev:
		case <-ctx.Done():
			return
		}
	}
}

// Stop cancels the run, closes the reader to unblock a parked Read, and
// waits for the reader to exit: when Stop returns, IsRunning is false and
// Events() is closed. A second Stop is a no-op through the closed done
// channel.
func (k *kernelImpl) Stop(ctx context.Context) error {
	k.mu.Lock()
	rd := k.rd
	k.mu.Unlock()
	k.run.Stop(func() {
		if rd != nil {
			_ = rd.Close() // wakes Read; a second Close returns ErrClosed, ignored
		}
	})
	return nil
}

// Close releases the eBPF objects exactly once. The facade stops a running
// probe before closing it, so the reader is never reading a closed
// collection here.
func (k *kernelImpl) Close() error {
	k.mu.Lock()
	l, c := k.tpLink, k.coll
	k.tpLink, k.coll = nil, nil
	k.mu.Unlock()

	var errs []error
	if l != nil {
		if err := l.Close(); err != nil {
			errs = append(errs, fmt.Errorf("hello probe: close tracepoint link: %w", err))
		}
	}
	if c != nil {
		c.Close() // ebpf.Collection.Close returns nothing
	}
	return errors.Join(errs...)
}

func (k *kernelImpl) IsRunning() bool { return k.run.IsRunning() }
