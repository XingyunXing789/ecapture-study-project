package bash

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl generates synthetic events (works on any platform).
// It honors the --pid/--comm filter the same way the kernel program does,
// so dry-run behaves like a real capture.
type mockImpl struct {
	pid     uint64
	comm    string
	running atomic.Bool
	cancel  context.CancelFunc
	tick    time.Duration // optional override for tests
}

// Configure stores the --pid/--comm filter values.
func (m *mockImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		m.pid = pf.GetPid()
		m.comm = pf.GetComm()
	}
}

// matches mirrors the kernel-side skip_event: exact pid, comm prefix.
func (m *mockImpl) matches(pid uint32, comm string) bool {
	if m.pid != 0 && uint64(pid) != m.pid {
		return false
	}
	if m.comm != "" && !strings.HasPrefix(comm, m.comm) {
		return false
	}
	return true
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.running.Store(true)
	go func() {
		defer cancel()
		m.loop(runCtx, ch)
	}()
	return nil
}

func (m *mockImpl) loop(ctx context.Context, ch chan<- domain.Event) {
	defer m.running.Store(false)
	// Close the channel when the sample is exhausted or ctx is cancelled so
	// the dispatcher and CLI terminate instead of waiting forever.
	defer close(ch)
	sample := []string{
		"whoami",
		"curl https://example.com/api -d '{\"user\":\"demo\"}'",
		"sudo apt install libbpf-dev",
		"git commit -m \"phase2: framework core\"",
		"echo captured-by-mock-probe",
	}
	interval := m.tick
	if interval <= 0 {
		interval = 300 * time.Millisecond
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for _, cmd := range sample {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			// comm matches what bpf_get_current_comm reports ("bash"), not
			// the executable path, so --comm behaves identically in dry-run.
			const pid = uint32(4242)
			const comm = "bash"
			if !m.matches(pid, comm) {
				continue
			}
			ev := &Event{
				at:      time.Now(),
				pid:     pid,
				comm:    comm,
				command: cmd,
			}
			select {
			case ch <- ev:
			case <-ctx.Done():
				return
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

func (m *mockImpl) IsRunning() bool { return m.running.Load() }
