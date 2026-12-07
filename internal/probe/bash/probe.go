// Package bash implements the bash-command capture probe.
// Phase 2: a MOCK probe that simulates capture by emitting fake events,
// so the whole framework runs on Windows. Phase 4 replaces the generator
// with real eBPF uprobes on readline() (upstream: kern/bash_kern.c).
package bash

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type Probe struct {
	name  string
	ctx   context.Context
	cfg   domain.Configuration
	ch    chan domain.Event
	mu    sync.Mutex
	start time.Time
	stop  func()
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "bash", ch: make(chan domain.Event, 128)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("bash probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("bash probe: invalid configuration: %w", err)
	}
	p.ctx, p.stop = context.WithCancel(ctx)
	p.cfg = cfg
	return nil
}

// Start launches the mock capture loop. In Phase 4 this attaches an eBPF
// uprobe to readline() and feeds real events instead.
func (p *Probe) Start(ctx context.Context) error {
	if p.ctx == nil {
		return fmt.Errorf("bash probe: not initialized")
	}
	p.mu.Lock()
	p.start = time.Now()
	p.mu.Unlock()
	go p.mockLoop()
	return nil
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

func (p *Probe) Stop(ctx context.Context) error {
	p.stop()
	return nil
}

func (p *Probe) Close() error { return nil }

func (p *Probe) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.start.IsZero() && p.ctx.Err() == nil
}

// mockLoop emits five synthetic "captured commands" then closes the channel,
// simulating what real eBPF events would look like.
func (p *Probe) mockLoop() {
	sample := []string{
		"whoami",
		"curl https://example.com/api -d '{\"user\":\"demo\"}'",
		"sudo apt install libbpf-dev",
		"git commit -m \"phase2: framework core\"",
		"echo captured-by-mock-probe",
	}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	defer close(p.ch)
	for _, cmd := range sample {
		select {
		case <-p.ctx.Done():
			return
		case <-tick.C:
			p.ch <- &Event{
				at:      time.Now(),
				pid:     uint32(4242),
				comm:    "/bin/bash",
				command: cmd,
			}
		}
	}
}
