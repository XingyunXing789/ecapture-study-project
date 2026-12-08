//go:build linux

package mysql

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
)

//go:embed mysql_bpf.o
var bpfObj []byte

const maxData = 512 // must match MAX_DATA in kern/mysql_kern.c

// bpfImpl hooks read() with tracepoints and streams MySQL packets.
type bpfImpl struct {
	coll    *ebpf.Collection
	links   []link.Link
	rd      *ringbuf.Reader
	cancel  context.CancelFunc
	running bool
	pid     uint64
	comm    string
}

// Configure stores the --pid/--comm filter. comm defaults to "mysqld".
func (b *bpfImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		b.pid = pf.GetPid()
		b.comm = pf.GetComm()
	}
	if b.comm == "" {
		b.comm = "mysqld"
	}
}

func (b *bpfImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("mysql probe: parse eBPF object: %w", err)
	}
	if err := ebpfutil.ApplyProcessFilter(spec, b.pid, b.comm); err != nil {
		return fmt.Errorf("mysql probe: apply process filter: %w", err)
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("mysql probe: load into kernel (are you root?): %w", err)
	}
	b.coll = coll

	for _, s := range []struct{ prog, tp string }{
		{"tracepoint__syscalls__sys_enter_read", "sys_enter_read"},
		{"tracepoint__syscalls__sys_exit_read", "sys_exit_read"},
	} {
		prog, ok := coll.Programs[s.prog]
		if !ok {
			b.cleanup()
			return fmt.Errorf("mysql probe: program %s not found in object", s.prog)
		}
		l, err := link.Tracepoint("syscalls", s.tp, prog, nil)
		if err != nil {
			b.cleanup()
			return fmt.Errorf("mysql probe: attach tracepoint %s: %w", s.tp, err)
		}
		b.links = append(b.links, l)
	}

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		b.cleanup()
		return fmt.Errorf("mysql probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	runCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.running = true
	go b.readLoop(runCtx, rd, ch)

	fmt.Fprintf(os.Stderr, "[mysql] attached tracepoints sys_enter_read/sys_exit_read (comm %q, pid %d)\n", b.comm, b.pid)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer func() { b.running = false }()
	// struct mysql_event { u32 pid; u32 len; char data[512]; }
	const dataOff = 8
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
				fmt.Fprintf(os.Stderr, "[mysql] ringbuf read: %v\n", err)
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
		payload := make([]byte, length)
		copy(payload, rec.RawSample[dataOff:dataOff+int(length)])

		select {
		case ch <- &Event{at: time.Now(), pid: pid, payload: payload}:
		case <-ctx.Done():
			return
		}
	}
}

func (b *bpfImpl) Stop(ctx context.Context) error {
	if b.cancel != nil {
		b.cancel()
	}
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

func (b *bpfImpl) IsRunning() bool { return b.running }
