//go:build !linux

// Non-Linux stub: eBPF is a Linux kernel technology. The stub plugs into the
// same facade Spec so the lifecycle contract is identical on every platform;
// only Start differs, failing with the reason.
package hello

import (
	"context"
	"fmt"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

type stubImpl struct{}

func newImpl() facade.Impl { return &stubImpl{} }

func (s *stubImpl) Configure(domain.Configuration) {}

func (s *stubImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	return fmt.Errorf("hello probe: eBPF capture requires Linux (use WSL2); not available on this platform")
}

func (s *stubImpl) Stop(context.Context) error { return nil }
func (s *stubImpl) Close() error               { return nil }
func (s *stubImpl) IsRunning() bool            { return false }
