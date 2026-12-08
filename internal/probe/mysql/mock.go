package mysql

import (
	"context"
	"strings"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl emits synthetic MySQL packets (any platform).
type mockImpl struct {
	running bool
	cancel  context.CancelFunc
	pid     uint64
	comm    string
}

// Configure mirrors the --pid/--comm filter for mock runs.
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
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.running = true
	go func() {
		defer func() { m.running = false }()
		defer close(ch)

		const mockPid = 27182
		const mockComm = "mysqld"

		if m.pid != 0 && m.pid != mockPid {
			return
		}
		if m.comm != "" && !strings.HasPrefix(mockComm, m.comm) {
			return
		}

		sample := [][]byte{
			packet(comQuery, "SELECT id, name FROM users WHERE id = 42"),
			packet(comQuery, "UPDATE users SET name = 'demo' WHERE id = 42"),
			packet(comPing, ""),
		}
		tick := time.NewTicker(400 * time.Millisecond)
		defer tick.Stop()
		for _, p := range sample {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
				ch <- &Event{at: time.Now(), pid: mockPid, payload: p}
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
func (m *mockImpl) IsRunning() bool { return m.running }
