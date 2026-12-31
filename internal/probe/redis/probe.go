// Package redis captures Redis commands (RESP plaintext) from redis-server.
// The shared lifecycle lives in internal/probe/facade; this package only
// supplies the redis event, the mock and eBPF implementations, and this spec.
package redis

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter keeps the mock and eBPF implementations reading --pid/--comm
// without importing internal/config.
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "redis",
		Buffer: 128,
		NewImpl: func(dryRun bool) facade.Impl {
			if dryRun {
				return &mockImpl{}
			}
			return &bpfImpl{}
		},
	})
}
