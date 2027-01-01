package hello

import (
	"math"
	"testing"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// filterConfig satisfies domain.Configuration and facade.ProcessFilter
// without importing internal/config (forbidden in probe packages by
// internal/archtest rule 3).
type filterConfig struct {
	pid  uint64
	comm string
}

func (filterConfig) Validate() error   { return nil }
func (filterConfig) GetDebug() bool    { return false }
func (c filterConfig) GetPid() uint64  { return c.pid }
func (c filterConfig) GetComm() string { return c.comm }

// bareConfig implements only domain.Configuration, like a caller that does
// not offer process filters at all.
type bareConfig struct{}

func (bareConfig) Validate() error { return nil }
func (bareConfig) GetDebug() bool  { return false }

var (
	_ domain.Configuration = filterConfig{}
	_ domain.Configuration = bareConfig{}
	_ interface {
		GetPid() uint64
		GetComm() string
	} = filterConfig{}
)

// TestPeerFilterSetReadsProcessSelection verifies Configure copies the
// --pid/--comm values out of the configuration. Before this existed hello's
// Configure was empty and both flags were silently ignored.
func TestPeerFilterSetReadsProcessSelection(t *testing.T) {
	var f peerFilter
	f.set(filterConfig{pid: 4242, comm: "sshd"})
	if f.pid != 4242 || f.comm != "sshd" {
		t.Fatalf("filter after set = %+v, want pid 4242 comm sshd", f)
	}

	// A configuration without process filters must not leave a stale
	// selection behind on a reused filter.
	f.set(bareConfig{})
	if f.pid != 0 || f.comm != "" {
		t.Fatalf("filter after bare set = %+v, want zero value", f)
	}
}

// TestPeerFilterMatchesProcessRule pins the userspace rule to the same
// semantics as the kernel probes and the mocks: exact pid when set, comm
// prefix when set, both combined with AND.
func TestPeerFilterMatchesProcessRule(t *testing.T) {
	cases := []struct {
		name     string
		cfg      filterConfig
		pid      uint32
		comm     string
		wantPass bool
	}{
		{"no filter accepts anything", filterConfig{}, 4242, "bash", true},
		{"exact pid matches", filterConfig{pid: 4242}, 4242, "bash", true},
		{"other pid rejected", filterConfig{pid: 4242}, 4243, "bash", false},
		{"comm prefix matches", filterConfig{comm: "ss"}, 4242, "sshd", true},
		{"comm mismatch rejected", filterConfig{comm: "ss"}, 4242, "bash", false},
		{"pid and comm combined", filterConfig{pid: 4242, comm: "ss"}, 4242, "sshd", true},
		{"pid ok comm mismatch", filterConfig{pid: 4242, comm: "ss"}, 4242, "bash", false},
		{"pid mismatch comm ok", filterConfig{pid: 4242, comm: "ss"}, 7, "sshd", false},
		// Validation rejects a pid above u32, but if one ever reaches the
		// filter it must match nothing rather than wrap to a small pid.
		{"pid above u32 matches nothing", filterConfig{pid: uint64(math.MaxUint32) + 1}, 0, "bash", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var f peerFilter
			f.set(tc.cfg)
			if got := f.matches(tc.pid, tc.comm); got != tc.wantPass {
				t.Fatalf("matches(%d, %q) = %v, want %v", tc.pid, tc.comm, got, tc.wantPass)
			}
		})
	}
}
