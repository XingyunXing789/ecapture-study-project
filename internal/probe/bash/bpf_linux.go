//go:build linux

package bash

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
)

//go:embed bash_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

// bpfImpl attaches a uretprobe to /bin/bash:readline and streams commands.
type bpfImpl struct {
	coll    *ebpf.Collection
	tpLink  link.Link
	rd      *ringbuf.Reader
	cancel  context.CancelFunc
	running bool
	pid     uint64
	comm    string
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
		return fmt.Errorf("bash probe: parse eBPF object: %w", err)
	}
	// Kernel-side filtering: write pid/comm into the filter_cfg map.
	if err := ebpfutil.ApplyProcessFilter(spec, b.pid, b.comm); err != nil {
		return fmt.Errorf("bash probe: apply process filter: %w", err)
	}
	// Section name does not imply program type with raw cilium/ebpf loading.
	if prog, ok := spec.Programs["BPF_URETPROBE_BASH_READLINE"]; ok {
		prog.Type = ebpf.Kprobe
	} else {
		return fmt.Errorf("bash probe: program BPF_URETPROBE_BASH_READLINE not found in object")
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("bash probe: load into kernel (are you root?): %w", err)
	}
	b.coll = coll

	prog := coll.Programs["BPF_URETPROBE_BASH_READLINE"]
	exe, err := link.OpenExecutable("/bin/bash")
	if err != nil {
		coll.Close()
		return fmt.Errorf("bash probe: open /bin/bash: %w", err)
	}
	retProbe, err := exe.Uretprobe("readline", prog, nil)
	if err != nil {
		coll.Close()
		return fmt.Errorf("bash probe: uretprobe readline (is bash dynamically linked with readline?): %w", err)
	}
	b.tpLink = retProbe

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		coll.Close()
		return fmt.Errorf("bash probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	runCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.running = true
	go b.readLoop(runCtx, rd, ch)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer func() { b.running = false }()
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
				fmt.Fprintf(stdErr, "[bash] ringbuf read: %v\n", err)
				continue
			}
		}
		// struct bash_event { u32 pid; char comm[16]; char str[256]; }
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

func (b *bpfImpl) Stop(ctx context.Context) error {
	if b.cancel != nil {
		b.cancel()
	}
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

func (b *bpfImpl) IsRunning() bool { return b.running }
