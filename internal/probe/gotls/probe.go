// Package gotls implements the Go-TLS capture probe (mock in Phase 2).
// Phase 5 replaces the generator with real uprobes on crypto/tls internals
// (upstream: kern/gotls_kern.c, internal/probe/gotls).
//
// Adding this module required NO framework changes — only this package and
// its register.go. That is the factory pattern paying off.
package gotls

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
	ch    chan domain.Event
	mu    sync.Mutex
	start time.Time
	stop  func()
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "gotls", ch: make(chan domain.Event, 128)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("gotls probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("gotls probe: invalid configuration: %w", err)
	}
	p.ctx, p.stop = context.WithCancel(ctx)
	return nil
}

func (p *Probe) Start(ctx context.Context) error {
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

// mockLoop emits synthetic TLS plaintext records, resembling what the real
// uprobe on crypto/tls.(*Conn).write would produce.
func (p *Probe) mockLoop() {
	sample := []struct{ dst, payload string }{
		{"example.com:443", "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"},
		{"example.com:443", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok"},
		{"api.local:8443", "POST /v1/echo HTTP/1.1\r\nHost: api.local\r\n\r\nhello"},
	}
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	defer close(p.ch)
	for _, s := range sample {
		select {
		case <-p.ctx.Done():
			return
		case <-tick.C:
			p.ch <- &Event{
				at:      time.Now(),
				pid:     5678,
				comm:    "gotls-demo-client",
				dst:     s.dst,
				payload: s.payload,
			}
		}
	}
}
