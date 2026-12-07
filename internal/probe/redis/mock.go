package redis

import (
	"context"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// mockImpl emits synthetic RESP commands (any platform).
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
		defer close(ch)
		sample := []string{
			"*3\r\n$3\r\nset\r\n$4\r\nname\r\n$5\r\nredis\r\n",
			"*2\r\n$3\r\nget\r\n$4\r\nname\r\n",
			"*2\r\n$4\r\nping\r\n$1\r\np\r\n",
			"*4\r\n$4\r\nlpush\r\n$4\r\njobs\r\n$5\r\nbuild\r\n$4\r\ntest\r\n",
		}
		tick := time.NewTicker(350 * time.Millisecond)
		defer tick.Stop()
		for _, s := range sample {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
				ch <- &Event{at: time.Now(), pid: 31337, payload: s}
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
