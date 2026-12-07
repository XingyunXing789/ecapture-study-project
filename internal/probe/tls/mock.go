package tls

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl generates synthetic TLS plaintext events (any platform).
type mockImpl struct {
	running bool
	cancel  context.CancelFunc
}

func (m *mockImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.running = true
	go func() {
		defer func() { m.running = false }()
		// Close the channel when the sample is exhausted so the dispatcher
		// and CLI terminate instead of waiting forever.
		defer close(ch)
		sample := []struct {
			dir     uint32
			payload string
		}{
			{DirOutbound, "GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: mock\r\n\r\n"},
			{DirInbound, "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html>mock</html>"},
			{DirOutbound, "POST /v1/login HTTP/1.1\r\nHost: api.local\r\nContent-Length: 26\r\n\r\n{\"user\":\"demo\",\"pw\":\"***\"}"},
		}
		tick := time.NewTicker(400 * time.Millisecond)
		defer tick.Stop()
		for _, s := range sample {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
				ch <- &Event{at: time.Now(), pid: 9999, comm: "mock-https-client",
					direction: s.dir, payload: s.payload}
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

func (m *mockImpl) Close() error   { return nil }
func (m *mockImpl) IsRunning() bool { return m.running }
