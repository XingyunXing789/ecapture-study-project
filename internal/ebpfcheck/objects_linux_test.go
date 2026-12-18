//go:build linux

// Package ebpfcheck verifies the contract between the C sources in kern/ and
// the Go probes that load them. It runs on Linux CI after scripts/build-bpf.sh
// has produced the objects, and skips on developer machines without them.
//
// The value: a rename in kern/*.c or in a probe's Programs[...] lookup is a
// runtime failure ("program not found in object") that unit tests using mocks
// can never catch. This test turns that runtime surprise into a build-time
// failure, without needing root or attaching a single uprobe.
package ebpfcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/cilium/ebpf"
)

// contract mirrors exactly what the Go probes look up by name.
type contract struct {
	probe    string
	object   string
	programs []string
	maps     []string
}

var contracts = []contract{
	{
		probe:    "hello",
		object:   "hello_bpf.o",
		programs: []string{"tracepoint__syscalls__sys_enter_execve"},
		maps:     []string{"events"},
	},
	{
		probe:    "bash",
		object:   "bash_bpf.o",
		programs: []string{"BPF_URETPROBE_BASH_READLINE"},
		maps:     []string{"events", "filter_cfg"},
	},
	{
		probe:    "zsh",
		object:   "zsh_bpf.o",
		programs: []string{"BPF_URETPROBE_ZSH_ZLEENTRY"},
		maps:     []string{"events", "filter_cfg"},
	},
	{
		probe:  "tls",
		object: "tls_bpf.o",
		programs: []string{
			"BPF_UPROBE_TLS_SSLWRITE",
			"BPF_UPROBE_TLS_SSLREAD_ENTRY",
			"BPF_URETPROBE_TLS_SSLREAD_EXIT",
		},
		maps: []string{"events", "filter_cfg"},
	},
	{
		probe:  "redis",
		object: "redis_bpf.o",
		programs: []string{
			"tracepoint__syscalls__sys_enter_read",
			"tracepoint__syscalls__sys_exit_read",
		},
		maps: []string{"events", "filter_cfg"},
	},
	{
		probe:  "mysql",
		object: "mysql_bpf.o",
		programs: []string{
			"tracepoint__syscalls__sys_enter_read",
			"tracepoint__syscalls__sys_exit_read",
		},
		maps: []string{"events", "filter_cfg"},
	},
}

func objectPath(c contract) string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "probe", c.probe, c.object)
}

// TestCompiledObjectsMatchGoContracts parses every compiled object with the
// same library the probes use, so the check covers ELF/BTF validity as well
// as the names. Skipped when objects have not been built (e.g. Windows, or a
// fresh checkout before running scripts/build-bpf.sh).
func TestCompiledObjectsMatchGoContracts(t *testing.T) {
	missing := 0
	for _, c := range contracts {
		path := objectPath(c)
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Logf("skip %s/%s: object not built (run scripts/build-bpf.sh on Linux)", c.probe, c.object)
			missing++
			continue
		}
		if err != nil {
			t.Fatalf("read %s/%s: %v", c.probe, c.object, err)
		}

		spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(data))
		if err != nil {
			t.Errorf("parse %s/%s: %v (stale object? rebuild with scripts/build-bpf.sh)", c.probe, c.object, err)
			continue
		}
		for _, name := range c.programs {
			if _, ok := spec.Programs[name]; !ok {
				t.Errorf("%s/%s: program %q missing (C SEC name changed?)", c.probe, c.object, name)
			}
		}
		for _, name := range c.maps {
			if _, ok := spec.Maps[name]; !ok {
				t.Errorf("%s/%s: map %q missing (C map renamed?)", c.probe, c.object, name)
			}
		}
	}
	if missing == len(contracts) {
		t.Skip("no compiled eBPF objects present; run scripts/build-bpf.sh on Linux")
	}
}
