//go:build linux

// Package ebpfutil contains small helpers shared by the eBPF probes.
package ebpfutil

import (
	"fmt"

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
func ApplyProcessFilter(spec *ebpf.CollectionSpec, pid uint64, comm string) error {
	m, ok := spec.Maps["filter_cfg"]
	if !ok {
		return nil
	}
	if len(comm) > 15 {
		return fmt.Errorf("comm %q exceeds 15 characters", comm)
	}
	cfg := FilterCfg{Pid: uint32(pid)}
	copy(cfg.Comm[:], comm)
	m.Contents = []ebpf.MapKV{{Key: uint32(0), Value: cfg}}
	return nil
}
