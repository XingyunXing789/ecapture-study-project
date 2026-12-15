//go:build linux

// Phase 3 hello probe: the first real eBPF module.
// Pipeline: tracepoint (kernel) -> ringbuf -> Go reader -> domain.Event.
// Requires root (or CAP_BPF + CAP_PERFMON) on Linux.
package hello

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

//go:embed hello_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

type Probe struct {
	name    string
	cfg     domain.Configuration
	ch      chan domain.Event
	coll    *ebpf.Collection
	tpLink  link.Link
	mu      sync.Mutex
	running bool
	stop    context.CancelFunc
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "hello", ch: make(chan domain.Event, 128)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("hello probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("hello probe: invalid configuration: %w", err)
	}
	p.cfg = cfg
	return nil
}

// Start loads the embedded eBPF object, attaches the execve tracepoint and
// spawns the ringbuf reader loop.
func (p *Probe) Start(ctx context.Context) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("hello probe: parse eBPF object: %w", err)
	}
	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("hello probe: load into kernel (are you root?): %w", err)
	}
	p.coll = coll

	prog, ok := coll.Programs["tracepoint__syscalls__sys_enter_execve"]
	if !ok {
		p.coll.Close()
		return fmt.Errorf("hello probe: program tracepoint__syscalls__sys_enter_execve not found")
	}

	l, err := link.Tracepoint("syscalls", "sys_enter_execve", prog, nil)
	if err != nil {
		p.coll.Close()
		return fmt.Errorf("hello probe: attach tracepoint: %w", err)
	}
	p.tpLink = l

	runCtx, cancel := context.WithCancel(ctx)
	p.stop = cancel
	p.mu.Lock()
	p.running = true
	p.mu.Unlock()

	go p.readLoop(runCtx)
	return nil
}

func (p *Probe) readLoop(ctx context.Context) {
	defer func() {
		p.mu.Lock()
		p.running = false
		p.mu.Unlock()
	}()

	eventsMap, ok := p.coll.Maps["events"]
	if !ok {
		fmt.Fprintln(stdErr, "[hello] events map not found")
		return
	}
	rd, err := ringbuf.NewReader(eventsMap)
	if err != nil {
		fmt.Fprintf(stdErr, "[hello] ringbuf reader: %v\n", err)
		return
	}
	defer func() {
		if err := rd.Close(); err != nil {
			fmt.Fprintf(stdErr, "[hello] ringbuf reader close: %v\n", err)
		}
	}()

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
		select {
		case p.ch <- ev:
		case <-ctx.Done():
			return
		}
	}
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

func (p *Probe) Stop(ctx context.Context) error {
	if p.stop != nil {
		p.stop()
	}
	return nil
}

func (p *Probe) Close() error {
	if p.tpLink != nil {
		_ = p.tpLink.Close()
	}
	if p.coll != nil {
		p.coll.Close()
	}
	return nil
}

func (p *Probe) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}
