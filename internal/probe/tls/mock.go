package tls

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl generates synthetic TLS plaintext events (any platform).
type mockImpl struct {
	running atomic.Bool
	cancel  context.CancelFunc
	pid     uint64
	comm    string
	tick    time.Duration // optional override for tests
}

// Configure mirrors the --pid/--comm filter for mock runs, so dry-run output
// behaves like the real probe.
func (m *mockImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		m.pid = pf.GetPid()
		m.comm = pf.GetComm()
	}
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.running.Store(true)
	go func() {
		defer cancel()
		defer m.running.Store(false)
		// Close the channel when the sample is exhausted or ctx is cancelled
		// so the dispatcher and CLI terminate instead of waiting forever.
		defer close(ch)

		const mockPid = 9999
		const mockComm = "mock-https-client"

		// The mock only ever produces events from one fake process, so a
		// filter that excludes it yields no output — same as the real probe.
		if m.pid != 0 && m.pid != mockPid {
			return
		}
		if m.comm != "" && !strings.HasPrefix(mockComm, m.comm) {
			return
		}

		sample := []struct {
			dir     uint32
			payload string
		}{
			{DirOutbound, "GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: mock\r\n\r\n"},
			{DirInbound, "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html>mock</html>"},
			{DirOutbound, "POST /v1/login HTTP/1.1\r\nHost: api.local\r\nContent-Length: 26\r\n\r\n{\"user\":\"demo\",\"pw\":\"***\"}"},
		}
		interval := m.tick
		if interval <= 0 {
			interval = 400 * time.Millisecond
		}
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for _, s := range sample {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
				ev := &Event{at: time.Now(), pid: mockPid, comm: mockComm,
					direction: s.dir, payload: s.payload}
				select {
				case ch <- ev:
				case <-runCtx.Done():
					return
				}
			}
		}
	}()
	return nil
}

func (m *mockImpl) Stop(ctx context.Context) error {
	if m.cancel != nil {
		m.cancel()
	}
	return nil
}

func (m *mockImpl) Close() error    { return nil }
func (m *mockImpl) IsRunning() bool { return m.running.Load() }
