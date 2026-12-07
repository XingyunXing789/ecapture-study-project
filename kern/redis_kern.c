// Redis command capture (RESP protocol is plaintext).
//
// Hooks the read() syscall with the sys_enter_read / sys_exit_read
// tracepoints, filtered in the kernel by process name. Commands arrive via
// read(), so the buffer is only valid at syscall EXIT; the buffer pointer is
// stashed at entry in an inflight map keyed by tid.
//
// NOTE: raw tracepoints (raw_tracepoint/sys_enter_read) are not available on
// every kernel (WSL2 rejects them with ENOENT), so we use the stable
// tracepoint interface. Its context layout is fixed for x86_64 and taken from
// /sys/kernel/tracing/events/syscalls/sys_enter_read/format:
//   common fields 0..8 | id 8..16 | fd 16..20 | pad 20..24 | buf 24..32 |
//   count 32..40
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

#define MAX_DATA 256

struct redis_event {
    __u32 pid;
    __u32 len;
    char data[MAX_DATA];
};

struct args_t {
    const char *buf;
    __u32 cap;
};

// x86_64 tracepoint contexts (see note above).
struct sys_enter_read_ctx {
    __u64 pad;
    long id;
    __u32 fd;
    __u32 _pad0;
    const char *buf;
    __u64 count;
};

struct sys_exit_read_ctx {
    __u64 pad;
    long id;
    long ret;
};

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 256 * 1024);
} events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 10240);
    __type(key, __u32);
    __type(value, struct args_t);
} inflight_reads SEC(".maps");

// Process filter, written by the Go side before load.
// pid == 0 means any process; comm[0] == 0 means any name.
// The Go side defaults comm to "redis" for this probe, so by default only
// redis processes are observed.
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

SEC("tracepoint/syscalls/sys_enter_read")
int tracepoint__syscalls__sys_enter_read(struct sys_enter_read_ctx *ctx)
{
    __u32 tid;
    struct args_t args = {};

    if (skip_event())
        return 0;

    tid = (__u32)bpf_get_current_pid_tgid();
    args.buf = ctx->buf;
    args.cap = (__u32)ctx->count;
    bpf_map_update_elem(&inflight_reads, &tid, &args, BPF_ANY);
    return 0;
}

SEC("tracepoint/syscalls/sys_exit_read")
int tracepoint__syscalls__sys_exit_read(struct sys_exit_read_ctx *ctx)
{
    __u32 tid;
    struct args_t *args;
    struct redis_event *e;
    long ret;
    __u32 len;

    if (skip_event())
        return 0;

    tid = (__u32)bpf_get_current_pid_tgid();
    args = bpf_map_lookup_elem(&inflight_reads, &tid);
    if (!args)
        return 0;

    ret = ctx->ret;
    if (ret <= 0)
        goto out;

    len = (__u32)ret;
    if (len > args->cap)
        len = args->cap;
    // Verifier needs a constant upper bound.
    len &= (MAX_DATA - 1);
    if (len == 0)
        goto out;

    e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        goto out;

    e->pid = bpf_get_current_pid_tgid() >> 32;
    if (bpf_probe_read_user(&e->data, len, args->buf) < 0) {
        bpf_ringbuf_discard(e, 0);
        goto out;
    }
    e->len = len;
    bpf_ringbuf_submit(e, 0);

out:
    bpf_map_delete_elem(&inflight_reads, &tid);
    return 0;
}
