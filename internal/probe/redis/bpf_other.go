//go:build !linux

package redis

import (
	"context"
	"fmt"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// bpfImpl stub for non-Linux platforms.
type bpfImpl struct{}

func (b *bpfImpl) Configure(cfg domain.Configuration) {}

func (b *bpfImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	return fmt.Errorf("redis probe: real capture requires Linux with root (use --dry-run for the mock)")
}

func (b *bpfImpl) Stop(ctx context.Context) error { return nil }
func (b *bpfImpl) Close() error                   { return nil }
func (b *bpfImpl) IsRunning() bool                { return false }
