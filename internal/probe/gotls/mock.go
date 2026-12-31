package gotls

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl generates synthetic TLS plaintext records, resembling what the
// real uprobe on crypto/tls.(*Conn).write will produce.
type mockImpl struct {
	tick    time.Duration // optional override for tests
	mu      sync.Mutex
	cancel  context.CancelFunc
	running atomic.Bool
}

// Configure accepts the validated configuration; the Phase 2 mock has no
// process filter to apply yet.
func (m *mockImpl) Configure(domain.Configuration) {}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()
	m.running.Store(true)
	go func() {
		defer close(ch)
		defer cancel()
		defer m.running.Store(false)
		m.loop(runCtx, ch)
	}()
	return nil
}

// loop emits synthetic TLS plaintext records. Every send selects on ctx so an
// abandoned Events() channel cannot strand the generator, and the channel is
// closed on every exit path.
func (m *mockImpl) loop(ctx context.Context, ch chan<- domain.Event) {
	sample := []struct{ dst, payload, direction string }{
		{"example.com:443", "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", "out"},
		{"example.com:443", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok", "in"},
		{"api.local:8443", "POST /v1/echo HTTP/1.1\r\nHost: api.local\r\n\r\nhello", "out"},
	}
	tickInterval := m.tick
	if tickInterval <= 0 {
		tickInterval = 400 * time.Millisecond
	}
	tick := time.NewTicker(tickInterval)
	defer tick.Stop()
	for _, s := range sample {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			ev := &Event{
				at:        time.Now(),
				pid:       5678,
				comm:      "gotls-demo-client",
				dst:       s.dst,
				direction: s.direction,
				payload:   s.payload,
			}
			select {
			case ch <- ev:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (m *mockImpl) Stop(context.Context) error {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (m *mockImpl) Close() error {
	return m.Stop(context.Background())
}

func (m *mockImpl) IsRunning() bool { return m.running.Load() }
