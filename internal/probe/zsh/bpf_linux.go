//go:build linux

package zsh

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/ebpfutil"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

//go:embed zsh_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

// bpfImpl attaches a uretprobe to /bin/zsh:zleentry and streams commands.
// The reader goroutine's exit handshake (synchronous Stop, closed Events(),
// race-free IsRunning) lives in the shared facade.RunState: before 0.14.25
// this file cancelled a context and returned, leaving the reader parked in
// ringbuf.Read until the next command arrived.
type bpfImpl struct {
	run facade.RunState

	coll   *ebpf.Collection
	tpLink link.Link
	rd     *ringbuf.Reader
	pid    uint64
	comm   string
}

// Configure stores the --pid/--comm filter values.
func (b *bpfImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		b.pid = pf.GetPid()
		b.comm = pf.GetComm()
	}
}

func (b *bpfImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("zsh probe: parse eBPF object: %w", err)
	}
	// Kernel-side filtering: write pid/comm into the filter_cfg map.
	if err := ebpfutil.ApplyProcessFilter(spec, b.pid, b.comm); err != nil {
		return fmt.Errorf("zsh probe: apply process filter: %w", err)
	}
	// Section name does not imply program type with raw cilium/ebpf loading.
	if prog, ok := spec.Programs["BPF_URETPROBE_ZSH_ZLEENTRY"]; ok {
		prog.Type = ebpf.Kprobe
	} else {
		return fmt.Errorf("zsh probe: program BPF_URETPROBE_ZSH_ZLEENTRY not found in object")
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("zsh probe: load into kernel (are you root?): %w", err)
	}
	b.coll = coll

	prog := coll.Programs["BPF_URETPROBE_ZSH_ZLEENTRY"]
	exe, err := link.OpenExecutable("/bin/zsh")
	if err != nil {
		coll.Close()
		return fmt.Errorf("zsh probe: open /bin/zsh: %w", err)
	}
	retProbe, err := exe.Uretprobe("zleentry", prog, nil)
	if err != nil {
		coll.Close()
		return fmt.Errorf("zsh probe: uretprobe zleentry (is zsh installed and does it export zleentry?): %w", err)
	}
	b.tpLink = retProbe

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		_ = b.tpLink.Close() // release the already-attached uretprobe
		b.tpLink = nil
		coll.Close()
		return fmt.Errorf("zsh probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	// All fallible work is done: from here the reader guarantees finish().
	runCtx := b.run.Begin(ctx)
	go b.readLoop(runCtx, rd, ch)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer b.run.Finish(ch)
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
				fmt.Fprintf(stdErr, "[zsh] ringbuf read: %v\n", err)
				continue
			}
		}
		// struct zsh_event { u32 pid; char comm[16]; char str[256]; }
		if len(rec.RawSample) < 276 {
			continue
		}
		pid := binary.LittleEndian.Uint32(rec.RawSample[0:4])
		comm := strings.TrimRight(string(rec.RawSample[4:20]), "\x00")
		cmd := strings.TrimRight(string(rec.RawSample[20:276]), "\x00")
		ev := &Event{at: time.Now(), pid: pid, comm: comm, command: cmd}

		select {
		case ch <- ev:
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

func (b *bpfImpl) Close() error {
	if b.tpLink != nil {
		_ = b.tpLink.Close()
	}
	if b.rd != nil {
		_ = b.rd.Close()
	}
	if b.coll != nil {
		b.coll.Close()
	}
	return nil
}

func (b *bpfImpl) IsRunning() bool { return b.run.IsRunning() }
