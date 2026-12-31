package mysql

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// mockImpl emits synthetic MySQL packets (any platform). The run machinery
// lives in facade.Generator; this file only declares the script.
type mockImpl struct {
	pid  uint64
	comm string
	tick time.Duration // optional pace override for tests
	gen  facade.Generator
}

// Configure mirrors the --pid/--comm filter for mock runs. Without --comm the
// mock filters on "mysqld", the same process the real probe targets.
func (m *mockImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		m.pid = pf.GetPid()
		m.comm = pf.GetComm()
	}
	if m.comm == "" {
		m.comm = "mysqld"
	}
}

// packet builds a MySQL packet with a correct 3-byte length header.
func packet(cmd byte, body string) []byte {
	payload := append([]byte{cmd}, []byte(body)...)
	n := len(payload)
	return append([]byte{byte(n), byte(n >> 8), byte(n >> 16), 0}, payload...)
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	const (
		pid  = uint32(27182)
		comm = "mysqld"
	)
	sample := [][]byte{
		packet(comQuery, "SELECT id, name FROM users WHERE id = 42"),
		packet(comQuery, "UPDATE users SET name = 'demo' WHERE id = 42"),
		packet(comPing, ""),
	}
	samples := make([]facade.Sample, len(sample))
	for i, p := range sample {
		samples[i] = facade.Sample{
			PID:  pid,
			Comm: comm,
			New: func(at time.Time) domain.Event {
				return &Event{at: at, pid: pid, payload: p}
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
