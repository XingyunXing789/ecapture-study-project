// Package bash implements bash command capture.
// Two implementations share one probe facade:
//   - mock (any platform, --dry-run): synthetic events
//   - eBPF uretprobe on /bin/bash:readline (Linux + root)
//
// The shared lifecycle lives in internal/probe/facade; this package only
// supplies the bash event, the two implementations, and this spec.
package bash

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter keeps the mock and eBPF implementations reading --pid/--comm
// without importing internal/config.
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "bash",
		Buffer: 128,
		NewImpl: func(dryRun bool) facade.Impl {
			if dryRun {
				return &mockImpl{}
			}
			return &bpfImpl{}
		},
	})
}
