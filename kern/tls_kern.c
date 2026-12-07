// TLS plaintext capture via eBPF uprobes on OpenSSL, both directions.
//
//   SSL_write (outbound): plaintext is in the buffer BEFORE encryption, so a
//     uprobe on function entry reads it directly.
//   SSL_read  (inbound):  the buffer is only filled when the call RETURNS, so
//     we stash the buffer pointer on entry and read it from a uretprobe.
//     Return-value registers are not reliable at return time, hence the map.
//
// Same technique as upstream kern/openssl.h (Apache 2.0), re-implemented.
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

#define MAX_DATA 512
#define DIR_OUT 0 // SSL_write
#define DIR_IN 1  // SSL_read

struct tls_event {
    __u32 pid;
    __u32 len;
    __u32 dir;
    char comm[16];
    char data[MAX_DATA];
};

// Arguments saved between SSL_read entry and return, keyed by tid.
// Use the thread id (low 32 bits) so concurrent threads in one process do
// not clobber each other's pending read.
struct args_t {
    const char *buf;
    __u32 cap;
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

// emit copies up to len bytes from user memory into a ringbuf event.
static __always_inline void emit(const char *buf, __u32 len, __u32 dir)
{
    struct tls_event *e;

    if (!buf || len == 0)
        return;
    // Constant-bounded length: the verifier cannot reason about arbitrary
    // register values, so mask to a provable bound.
    len &= (MAX_DATA - 1);
    if (len == 0)
        return;

    e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        return;

    e->pid = bpf_get_current_pid_tgid() >> 32;
    e->dir = dir;
    bpf_get_current_comm(&e->comm, sizeof(e->comm));

    long n = bpf_probe_read_user_str(&e->data, len, buf);
    if (n <= 0) {
        // Non-plaintext records may not be NUL-terminated: read raw bytes.
        if (bpf_probe_read_user(&e->data, len, buf) < 0) {
            bpf_ringbuf_discard(e, 0);
            return;
        }
    }
    e->len = len;
    bpf_ringbuf_submit(e, 0);
}

// SSL_write(SSL *ssl, const void *buf, int num)
// x86_64 SysV: RDI=ssl, RSI=buf, RDX=num.
SEC("uprobe_tls_sslwrite")
int BPF_UPROBE_TLS_SSLWRITE(struct pt_regs *ctx)
{
    emit((const char *)PT_REGS_PARM2(ctx), (__u32)PT_REGS_PARM3(ctx), DIR_OUT);
    return 0;
}

// SSL_read(SSL *ssl, void *buf, int num) — entry: remember the buffer.
SEC("uprobe_tls_sslread_entry")
int BPF_UPROBE_TLS_SSLREAD_ENTRY(struct pt_regs *ctx)
{
    __u32 tid = (__u32)bpf_get_current_pid_tgid();
    struct args_t args = {};

    args.buf = (const char *)PT_REGS_PARM2(ctx);
    args.cap = (__u32)PT_REGS_PARM3(ctx);
    bpf_map_update_elem(&inflight_reads, &tid, &args, BPF_ANY);
    return 0;
}

// SSL_read — return: the return value is the number of bytes actually read.
SEC("uretprobe_tls_sslread_exit")
int BPF_URETPROBE_TLS_SSLREAD_EXIT(struct pt_regs *ctx)
{
    __u32 tid = (__u32)bpf_get_current_pid_tgid();
    struct args_t *args;
    long ret;

    args = bpf_map_lookup_elem(&inflight_reads, &tid);
    if (!args)
        return 0;

    ret = PT_REGS_RC(ctx);
    if (ret > 0) {
        __u32 len = (__u32)ret;
        if (len > args->cap)
            len = args->cap;
        emit(args->buf, len, DIR_IN);
    }

    bpf_map_delete_elem(&inflight_reads, &tid);
    return 0;
}
