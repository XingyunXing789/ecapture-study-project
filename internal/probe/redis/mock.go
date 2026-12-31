package redis

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// mockImpl emits synthetic RESP commands (any platform). The run machinery
// lives in facade.Generator; this file only declares the script.
type mockImpl struct {
	pid  uint64
	comm string
	tick time.Duration // optional pace override for tests
	gen  facade.Generator
}

// Configure mirrors the --pid/--comm filter for mock runs. Without --comm the
// mock filters on "redis", the prefix of the server process the real probe
// targets.
func (m *mockImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		m.pid = pf.GetPid()
		m.comm = pf.GetComm()
	}
	if m.comm == "" {
		m.comm = "redis"
	}
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	const (
		pid  = uint32(31337)
		comm = "redis-server"
	)
	sample := []string{
		"*3\r\n$3\r\nset\r\n$4\r\nname\r\n$5\r\nredis\r\n",
		"*2\r\n$3\r\nget\r\n$4\r\nname\r\n",
		"*2\r\n$4\r\nping\r\n$1\r\np\r\n",
		"*4\r\n$5\r\nlpush\r\n$4\r\njobs\r\n$5\r\nbuild\r\n$4\r\ntest\r\n",
	}
	samples := make([]facade.Sample, len(sample))
	for i, s := range sample {
		samples[i] = facade.Sample{
			PID:  pid,
			Comm: comm,
			New: func(at time.Time) domain.Event {
				return &Event{at: at, pid: pid, payload: s}
			},
		}
	}
	interval := m.tick
	if interval <= 0 {
		interval = 350 * time.Millisecond
	}
	return m.gen.Run(ctx, ch, interval, func(p uint32, c string) bool {
		return facade.MatchProcess(m.pid, m.comm, p, c)
	}, samples)
}

func (m *mockImpl) Stop(ctx context.Context) error { return m.gen.Stop(ctx) }
func (m *mockImpl) Close() error                   { return m.gen.Close() }
func (m *mockImpl) IsRunning() bool                { return m.gen.IsRunning() }
