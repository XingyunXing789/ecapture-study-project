// Phase 4: bash command capture via uretprobe on readline().
// bash calls readline() interactively; the return value (RAX) is a char*
// to the entered command. We read it with bpf_probe_read_user_str.
// Same technique as upstream kern/bash_kern.c (Apache 2.0), re-implemented.
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

struct bash_event {
    __u32 pid;
    char comm[16];
    char str[256];
};

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 256 * 1024);
} events SEC(".maps");

// Program type (BPF_PROG_TYPE_KPROBE) is set explicitly on the Go side;
// attachment happens as a uretprobe on /bin/bash:readline.
SEC("uretprobe_bash_readline")
int BPF_URETPROBE_BASH_READLINE(struct pt_regs *ctx)
{
    struct bash_event *e;
    const char *cmdline;

    cmdline = (const char *)PT_REGS_RC(ctx);
    if (!cmdline)
        return 0;

    e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        return 0;

    e->pid = bpf_get_current_pid_tgid() >> 32;
    bpf_get_current_comm(&e->comm, sizeof(e->comm));
    long n = bpf_probe_read_user_str(&e->str, sizeof(e->str), cmdline);
    if (n <= 0) {
        bpf_ringbuf_discard(e, 0);
        return 0;
    }

    bpf_ringbuf_submit(e, 0);
    return 0;
}
