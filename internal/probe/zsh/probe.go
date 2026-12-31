// Package zsh implements zsh command capture.
// Two implementations share one probe facade:
//   - mock (any platform, --dry-run): synthetic events
//   - eBPF uretprobe on /bin/zsh:zleentry (Linux + root)
//
// The shared lifecycle lives in internal/probe/facade; this package only
// supplies the zsh event, the two implementations, and this spec.
package zsh

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter keeps the mock and eBPF implementations reading --pid/--comm
// without importing internal/config.
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "zsh",
		Buffer: 128,
		NewImpl: func(dryRun bool) facade.Impl {
			if dryRun {
				return &mockImpl{}
			}
			return &bpfImpl{}
		},
	})
}
