// Package tls captures TLS plaintext via eBPF uprobe on OpenSSL SSL_write
// (Phase 5). The shared lifecycle lives in internal/probe/facade; this
// package only supplies the tls event, the mock and eBPF implementations,
// and this spec.
package tls

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter keeps the mock and eBPF implementations reading --pid/--comm
// without importing internal/config.
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "tls",
		Buffer: 256,
		NewImpl: func(dryRun bool) facade.Impl {
			if dryRun {
				return &mockImpl{}
			}
			return &bpfImpl{}
		},
	})
}
