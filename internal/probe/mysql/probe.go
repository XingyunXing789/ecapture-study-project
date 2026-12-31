// Package mysql captures SQL queries from the MySQL server.
// The shared lifecycle lives in internal/probe/facade; this package only
// supplies the mysql event, the mock and eBPF implementations, and this spec.
package mysql

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter keeps the mock and eBPF implementations reading --pid/--comm
// without importing internal/config.
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "mysql",
		Buffer: 128,
		NewImpl: func(dryRun bool) facade.Impl {
			if dryRun {
				return &mockImpl{}
			}
			return &bpfImpl{}
		},
	})
}
