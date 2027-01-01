package tls

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// mockImpl generates synthetic TLS plaintext events (any platform).
// The run machinery lives in facade.Generator; this file only declares the
// script: the simulated process, the plaintext chunks and the pace.
type mockImpl struct {
	pid  uint64
	comm string
	tick time.Duration // optional pace override for tests
	gen  facade.Generator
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
	// The mock only ever produces events from one fake process, so a filter
	// that excludes it yields no output — same as the real probe. The comm
	// must fit the kernel TASK_COMM_LEN (15 bytes + NUL): a longer name cannot
	// come from bpf_get_current_comm and config.Validate rejects it as --comm,
	// which would make the mock's own identity unselectable. It used to be
	// "mock-https-client" (17 bytes).
	const (
		pid  = uint32(9999)
		comm = "mock-tls-client"
	)
	sample := []struct {
		dir     uint32
		payload string
	}{
		{DirOutbound, "GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: mock\r\n\r\n"},
		{DirInbound, "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html>mock</html>"},
		{DirOutbound, "POST /v1/login HTTP/1.1\r\nHost: api.local\r\nContent-Length: 26\r\n\r\n{\"user\":\"demo\",\"pw\":\"***\"}"},
	}
	samples := make([]facade.Sample, len(sample))
	for i, s := range sample {
		samples[i] = facade.Sample{
			PID:  pid,
			Comm: comm,
			New: func(at time.Time) domain.Event {
				return &Event{at: at, pid: pid, comm: comm, direction: s.dir, payload: s.payload}
			},
		}
	}
	interval := m.tick
	if interval <= 0 {
		interval = 400 * time.Millisecond
	}
	return m.gen.Run(ctx, ch, interval, func(p uint32, c string) bool {
		return facade.MatchProcess(m.pid, m.comm, p, c)
	}, samples)
}

func (m *mockImpl) Stop(ctx context.Context) error { return m.gen.Stop(ctx) }
func (m *mockImpl) Close() error                   { return m.gen.Close() }
func (m *mockImpl) IsRunning() bool                { return m.gen.IsRunning() }
