// zsh command capture via uretprobe on zleentry().
// zsh does not use readline; interactive lines pass through the Zsh Line
// Editor (ZLE). zleentry() is the ZLE entry point whose return value is a
// char* to the finished line, so the same return-probe technique as the
// bash module applies. Same concept as upstream kern/zsh_kern.c (Apache 2.0),
// re-implemented independently.
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

struct zsh_event {
    __u32 pid;
    char comm[16];
    char str[256];
};

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 256 * 1024);
} events SEC(".maps");

// Program type (BPF_PROG_TYPE_KPROBE) is set explicitly on the Go side;
// attachment happens as a uretprobe on /bin/zsh:zleentry.
SEC("uretprobe_zsh_zleentry")
int BPF_URETPROBE_ZSH_ZLEENTRY(struct pt_regs *ctx)
{
    struct zsh_event *e;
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
