// Package hello is the first real eBPF probe: a tracepoint on execve that
// turns every process start into a domain.Event.
//
// Unlike the mock/eBPF probe pairs (bash, zsh, tls, mysql, redis, gotls),
// hello has no dry-run mock: the Spec below ignores dryRun and always builds
// the platform implementation. Until 0.14.24 hello still hand-wrote its
// lifecycle (a Probe struct with mutex, cancel, running flag), and the copy
// had drifted from the shared facade exactly like the mock copies did: Stop
// returned before the reader exited, Close released the eBPF objects under a
// live reader, and Events() was never closed. The lifecycle now lives in the
// facade once; this package only supplies the per-platform Impl.
package hello

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// NewProbe returns the hello probe. The non-Linux stub fails in Start with a
// clear message; the lifecycle contract is identical on every platform
// because the facade owns it.
func NewProbe() (domain.Probe, error) {
	return facade.New(facade.Spec{
		Name:   "hello",
		Buffer: 128,
		NewImpl: func(bool) facade.Impl {
			return newImpl()
		},
	})
}
