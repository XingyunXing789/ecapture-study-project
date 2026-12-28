// Package redis captures Redis commands (RESP plaintext) from redis-server.
// Facade pattern shared with package bash/tls: --dry-run -> mock; otherwise
// real eBPF raw tracepoints (Linux + root).
package redis

import (
	"context"
	"fmt"
	"sync"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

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
type Probe struct {
	name   string
	ch     chan domain.Event
	impl   impl
	ctx    context.Context
	cancel context.CancelCauseFunc
	mu     sync.Mutex
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "redis", ch: make(chan domain.Event, 128)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("redis probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("redis probe: invalid configuration: %w", err)
	}
	if p.cancel != nil {
		p.cancel(fmt.Errorf("redis probe: re-initialized"))
	}
	p.ctx, p.cancel = context.WithCancelCause(ctx)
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
		return fmt.Errorf("redis probe: not initialized")
	}
	return p.impl.Start(ctx, p.ch)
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
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.impl == nil {
		return false
	}
	return p.impl.IsRunning()
}
