// Package bash implements bash command capture.
// Two implementations share one probe facade:
//   - mock (any platform, --dry-run): synthetic events
//   - eBPF uretprobe on /bin/bash:readline (Linux + root)
//
// The facade picks the implementation in Initialize based on config.
package bash

import (
	"context"
	"fmt"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// dryRunConfig lets Initialize detect mock mode without importing config.
type dryRunConfig interface {
	GetDryRun() bool
}

// processFilter lets probes read --pid/--comm without importing config.
type processFilter interface {
	GetPid() uint64
	GetComm() string
}

type impl interface {
	Configure(cfg domain.Configuration)
	Start(ctx context.Context, ch chan<- domain.Event) error
	Stop(ctx context.Context) error
	Close() error
	IsRunning() bool
}

// Probe is the facade registered in the factory.
// A probe instance is reusable: every Initialize starts a new run with a
// fresh Events() channel because the previous generator closed the old one.
type Probe struct {
	name    string
	cfg     domain.Configuration
	ch      chan domain.Event
	impl    impl
	ctx     context.Context
	cancel  context.CancelCauseFunc
	started bool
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
	// Each run owns a fresh channel: the generator of the previous run closed
	// the old one, so reusing it would panic on the next send or close.
	p.ch = make(chan domain.Event, 128)
	p.started = false
	if p.cancel != nil {
		p.cancel(fmt.Errorf("bash probe: re-initialized"))
	}
	p.ctx, p.cancel = context.WithCancelCause(ctx)
	p.cfg = cfg

	if dr, ok := cfg.(dryRunConfig); ok && dr.GetDryRun() {
		p.impl = &mockImpl{}
	} else {
		p.impl = &bpfImpl{}
	}
	p.impl.Configure(cfg)
	return nil
}

func (p *Probe) Start(ctx context.Context) error {
	if p.impl == nil {
		return fmt.Errorf("bash probe: not initialized")
	}
	if p.started {
		return fmt.Errorf("bash probe: already started")
	}
	if err := p.impl.Start(ctx, p.ch); err != nil {
		return err
	}
	p.started = true
	return nil
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

func (p *Probe) Stop(ctx context.Context) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel(fmt.Errorf("probe stopped"))
	if p.impl == nil {
		return nil
	}
	return p.impl.Stop(ctx)
}

func (p *Probe) Close() error {
	if p.impl == nil {
		return nil
	}
	return p.impl.Close()
}

func (p *Probe) IsRunning() bool {
	if p.impl == nil {
		return false
	}
	return p.impl.IsRunning()
}
