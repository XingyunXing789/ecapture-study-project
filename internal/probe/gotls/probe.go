// Package gotls implements the Go-TLS capture probe (mock in Phase 2).
// Phase 5 replaces the generator with real uprobes on crypto/tls internals
// (upstream: kern/gotls_kern.c, internal/probe/gotls).
//
// Like bash, zsh, tls, mysql and redis, the lifecycle lives in the shared
// internal/probe/facade; this package only supplies the event, the mock
// implementation and its Spec. gotls was the last probe still carrying its
// own hand-written Probe struct, so a lifecycle fix used to need six edits.
package gotls

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// processFilter lets the mock implementation read --pid/--comm without
// importing internal/config (forbidden by internal/archtest rule 3).
type processFilter = facade.ProcessFilter

func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "gotls",
		Buffer: 128,
		NewImpl: func(dryRun bool) facade.Impl {
			// Phase 2: only the mock generator exists, so dry-run and the
			// non-dry-run path both use it. The real crypto/tls uprobe
			// implementation (Phase 5) will be returned for !dryRun.
			_ = dryRun
			return &mockImpl{}
		},
	})
}
