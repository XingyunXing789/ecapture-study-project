//go:build !linux

// Stub for non-Linux platforms: eBPF is a Linux kernel technology.
package hello

import (
	"context"
	"fmt"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type Probe struct {
	name string
	ch   chan domain.Event
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "hello", ch: make(chan domain.Event, 1)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	// Same contract as the Linux build and the shared facade: a nil
	// Configuration is an error, never a nil-interface panic.
	if cfg == nil {
		return fmt.Errorf("hello probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("hello probe: invalid configuration: %w", err)
	}
	return nil
}

func (p *Probe) Start(ctx context.Context) error {
	return fmt.Errorf("hello probe: eBPF capture requires Linux (use WSL2); not available on %s", "this platform")
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

func (p *Probe) Stop(ctx context.Context) error { return nil }
func (p *Probe) Close() error                   { return nil }
func (p *Probe) IsRunning() bool                { return false }
