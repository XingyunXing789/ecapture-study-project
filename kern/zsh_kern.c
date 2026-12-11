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

// Process filter, written by the Go side before load.
// pid == 0 means any process; comm[0] == 0 means any name.
struct filter_cfg {
    __u32 pid;
    __u32 _pad;
    char comm[16];
};

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, struct filter_cfg);
} filter_cfg SEC(".maps");

static __always_inline int skip_event(void)
{
    __u32 zero = 0;
    struct filter_cfg *f = bpf_map_lookup_elem(&filter_cfg, &zero);

    if (!f)
        return 0;
    if (f->pid != 0 && (__u32)(bpf_get_current_pid_tgid() >> 32) != f->pid)
        return 1;
    if (f->comm[0] != 0) {
        char comm[16];
        bpf_get_current_comm(&comm, sizeof(comm));
#pragma unroll
        for (int i = 0; i < 16; i++) {
            if (f->comm[i] == 0)
                break;
            if (comm[i] != f->comm[i])
                return 1;
        }
    }
    return 0;
}

// Program type (BPF_PROG_TYPE_KPROBE) is set explicitly on the Go side;
// attachment happens as a uretprobe on /bin/zsh:zleentry.
SEC("uretprobe_zsh_zleentry")
int BPF_URETPROBE_ZSH_ZLEENTRY(struct pt_regs *ctx)
{
    struct zsh_event *e;
    const char *cmdline;

    if (skip_event())
        return 0;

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
