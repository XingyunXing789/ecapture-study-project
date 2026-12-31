package bash

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// mockImpl generates synthetic bash commands (works on any platform).
// The run machinery lives in facade.Generator; this file only declares the
// script: the simulated process, the sample commands and the pace.
type mockImpl struct {
	pid  uint64
	comm string
	tick time.Duration // optional pace override for tests
	gen  facade.Generator
}

// Configure stores the --pid/--comm filter values.
func (m *mockImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		m.pid = pf.GetPid()
		m.comm = pf.GetComm()
	}
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	// comm matches what bpf_get_current_comm reports ("bash"), not the
	// executable path, so --comm behaves identically in dry-run.
	const (
		pid  = uint32(4242)
		comm = "bash"
	)
	cmds := []string{
		"whoami",
		"curl https://example.com/api -d '{\"user\":\"demo\"}'",
		"sudo apt install libbpf-dev",
		"git commit -m \"phase2: framework core\"",
		"echo captured-by-mock-probe",
	}
	samples := make([]facade.Sample, len(cmds))
	for i, cmd := range cmds {
		samples[i] = facade.Sample{
			PID:  pid,
			Comm: comm,
			New: func(at time.Time) domain.Event {
				return &Event{at: at, pid: pid, comm: comm, command: cmd}
			},
		}
	}
	interval := m.tick
	if interval <= 0 {
		interval = 300 * time.Millisecond
	}
	return m.gen.Run(ctx, ch, interval, func(p uint32, c string) bool {
		return facade.MatchProcess(m.pid, m.comm, p, c)
	}, samples)
}

func (m *mockImpl) Stop(ctx context.Context) error { return m.gen.Stop(ctx) }
func (m *mockImpl) Close() error                   { return m.gen.Close() }
func (m *mockImpl) IsRunning() bool                { return m.gen.IsRunning() }
