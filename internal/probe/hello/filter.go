package hello

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

// peerFilter holds the --pid/--comm selection of one hello run.
//
// Unlike the other kernel probes, hello's eBPF object carries no filter_cfg
// map, so the kernel cannot drop events for us. Its Configure used to accept
// the configuration and ignore it, which meant "hello --pid 123" silently
// traced every execve on the system. peerFilter applies the same rule the
// mock probes use (facade.MatchProcess: exact pid when non-zero, comm prefix
// when set) in userspace, before the reader emits an event.
//
// This file has no build tag so the matching logic is testable on every OS.
type peerFilter struct {
	pid  uint64
	comm string
}

// set records the process selection from a validated configuration. A
// configuration that does not expose process filters (neither the CLI's
// CommonConfig nor the mocks') leaves the filter accepting everything.
func (f *peerFilter) set(cfg domain.Configuration) {
	*f = peerFilter{}
	if pf, ok := cfg.(facade.ProcessFilter); ok {
		f.pid = pf.GetPid()
		f.comm = pf.GetComm()
	}
}

// matches reports whether an event from pid/comm passes the selection.
func (f peerFilter) matches(pid uint32, comm string) bool {
	return facade.MatchProcess(f.pid, f.comm, pid, comm)
}
