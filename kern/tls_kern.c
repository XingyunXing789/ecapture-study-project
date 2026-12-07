// Phase 5: TLS plaintext capture via uprobe on OpenSSL SSL_write.
// SSL_write(SSL *ssl, const void *buf, int num) — the plaintext buffer is
// handed to us in registers BEFORE encryption, so no key extraction and no
// MITM proxy are needed. Same technique as upstream kern/openssl.h
// (Apache 2.0), reduced to the outbound direction.
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "Dual MIT/GPL";

#define MAX_DATA 512

struct tls_event {
    __u32 pid;
    __u32 len;
    char comm[16];
    char data[MAX_DATA];
};

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 256 * 1024);
} events SEC(".maps");

// Attached by the Go side as a uprobe on libssl's SSL_write.
// x86_64 SysV ABI: RDI=ssl, RSI=buf, RDX=num -> PT_REGS_PARM2/3.
SEC("uprobe_tls_sslwrite")
int BPF_UPROBE_TLS_SSLWRITE(struct pt_regs *ctx)
{
    struct tls_event *e;
    const char *buf;
    __u32 len;

    buf = (const char *)PT_REGS_PARM2(ctx);
    if (!buf)
        return 0;

    // The verifier cannot reason about the signed register value, so we
    // mask it to a provable constant bound: len < MAX_DATA.
    len = (__u32)PT_REGS_PARM3(ctx);
    len &= (MAX_DATA - 1);
    if (len == 0)
        return 0;

    e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        return 0;

    e->pid = bpf_get_current_pid_tgid() >> 32;
    bpf_get_current_comm(&e->comm, sizeof(e->comm));

    long n = bpf_probe_read_user_str(&e->data, len, buf);
    if (n <= 0) {
        // Binary payloads (e.g. non-plaintext TLS writes) may not be
        // NUL-terminated; read raw bytes instead.
        if (bpf_probe_read_user(&e->data, len, buf) < 0) {
            bpf_ringbuf_discard(e, 0);
            return 0;
        }
    }
    e->len = len;

    bpf_ringbuf_submit(e, 0);
    return 0;
}
