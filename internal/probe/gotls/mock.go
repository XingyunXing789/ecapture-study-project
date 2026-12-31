package gotls

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// mockImpl generates synthetic TLS plaintext records, resembling what the
// real uprobe on crypto/tls.(*Conn).write will produce. The run machinery
// lives in facade.Generator; this file only declares the script.
type mockImpl struct {
	tick time.Duration // optional pace override for tests
	gen  facade.Generator
}

// Configure accepts the validated configuration; the Phase 2 mock has no
// process filter to apply yet.
func (m *mockImpl) Configure(domain.Configuration) {}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	const (
		pid  = uint32(5678)
		comm = "gotls-demo-client"
	)
	sample := []struct{ dst, payload, direction string }{
		{"example.com:443", "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", "out"},
		{"example.com:443", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok", "in"},
		{"api.local:8443", "POST /v1/echo HTTP/1.1\r\nHost: api.local\r\n\r\nhello", "out"},
	}
	samples := make([]facade.Sample, len(sample))
	for i, s := range sample {
		samples[i] = facade.Sample{
			PID:  pid,
			Comm: comm,
			New: func(at time.Time) domain.Event {
				return &Event{at: at, pid: pid, comm: comm, dst: s.dst, direction: s.direction, payload: s.payload}
			},
		}
	}
	interval := m.tick
	if interval <= 0 {
		interval = 400 * time.Millisecond
	}
	// No match predicate: the gotls mock does not emulate --pid/--comm yet.
	return m.gen.Run(ctx, ch, interval, nil, samples)
}

func (m *mockImpl) Stop(ctx context.Context) error { return m.gen.Stop(ctx) }
func (m *mockImpl) Close() error                   { return m.gen.Close() }
func (m *mockImpl) IsRunning() bool                { return m.gen.IsRunning() }
