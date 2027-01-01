//go:build linux

// Package ebpfutil contains small helpers shared by the eBPF probes.
package ebpfutil

import (
	"fmt"
	"math"

	"github.com/cilium/ebpf"
)

// FilterCfg mirrors struct filter_cfg in the kernel programs:
// u32 pid; u32 pad; char comm[16].
type FilterCfg struct {
	Pid  uint32
	Pad  uint32
	Comm [16]byte
}

// ApplyProcessFilter populates the "filter_cfg" array map in the collection
// spec, so the kernel drops non-matching events before they reach the
// ringbuf. Objects without such a map are left untouched.
//
// The pid is stored as a u32 because the kernel struct is u32. Callers must
// have passed config.Validate, which rejects pids above math.MaxUint32; the
// guard here is defense in depth, since a wrapped pid could become 0, the
// kernel's "any process" sentinel.
func ApplyProcessFilter(spec *ebpf.CollectionSpec, pid uint64, comm string) error {
	m, ok := spec.Maps["filter_cfg"]
	if !ok {
		return nil
	}
	if pid > math.MaxUint32 {
		return fmt.Errorf("pid %d exceeds the 32-bit kernel filter field", pid)
	}
	if len(comm) > 15 {
		return fmt.Errorf("comm %q exceeds 15 bytes (kernel TASK_COMM_LEN is 16 including the NUL)", comm)
	}
	cfg := FilterCfg{Pid: uint32(pid)}
	copy(cfg.Comm[:], comm)
	m.Contents = []ebpf.MapKV{{Key: uint32(0), Value: cfg}}
	return nil
}
