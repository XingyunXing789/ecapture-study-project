package bash

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl generates synthetic events (works on any platform).
type mockImpl struct {
	running bool
	cancel  context.CancelFunc
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.running = true
	go m.loop(runCtx, ch)
	return nil
}

func (m *mockImpl) loop(ctx context.Context, ch chan<- domain.Event) {
	defer func() { m.running = false }()
	// Close the channel when the sample is exhausted so the dispatcher and
	// CLI terminate instead of waiting forever.
	defer close(ch)
	sample := []string{
		"whoami",
		"curl https://example.com/api -d '{\"user\":\"demo\"}'",
		"sudo apt install libbpf-dev",
		"git commit -m \"phase2: framework core\"",
		"echo captured-by-mock-probe",
	}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for _, cmd := range sample {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			ch <- &Event{
				at:      time.Now(),
				pid:     uint32(4242),
				comm:    "/bin/bash",
				command: cmd,
			}
		}
	}
}

func (m *mockImpl) Stop(ctx context.Context) error {
	if m.cancel != nil {
		m.cancel()
	}
	return nil
}

func (m *mockImpl) Close() error { return nil }

func (m *mockImpl) IsRunning() bool { return m.running }
