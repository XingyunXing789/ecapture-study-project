// Phase 3: minimal eBPF program — hello probe.
// Attaches to the sys_enter_execve tracepoint and emits one event per
// process exec, proving the full kernel -> user pipeline.
// Compiled with: clang -O2 -g -target bpf -c hello_kern.c -o hello_bpf.o
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

struct hello_event {
    __u32 pid;
    char comm[64];
};

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 256 * 1024);
} events SEC(".maps");

SEC("tracepoint/syscalls/sys_enter_execve")
int tracepoint__syscalls__sys_enter_execve(void *ctx)
{
    struct hello_event *e;
    struct task_struct *task;

    e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        return 0;

    task = (struct task_struct *)bpf_get_current_task_btf();
    e->pid = BPF_CORE_READ(task, pid);
    bpf_get_current_comm(&e->comm, sizeof(e->comm));

    bpf_ringbuf_submit(e, 0);
    return 0;
}
