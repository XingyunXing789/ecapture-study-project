//go:build linux

package tls

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/ebpfutil"
	"github.com/XingyunXing789/ecapture-study-project/internal/probe/facade"
)

//go:embed tls_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

const maxData = 512 // must match MAX_DATA in kern/tls_kern.c

// bpfImpl attaches uprobes to libssl's SSL_write and SSL_read.
// The reader goroutine's exit handshake (synchronous Stop, closed Events(),
// race-free IsRunning) lives in the shared facade.RunState: before 0.14.25
// this file cancelled a context and returned, leaving the reader parked in
// ringbuf.Read until the next TLS record arrived.
type bpfImpl struct {
	run facade.RunState

	coll  *ebpf.Collection
	links []link.Link
	rd    *ringbuf.Reader
	pid   uint64
	comm  string
}

// Configure stores the --pid/--comm filter values.
func (b *bpfImpl) Configure(cfg domain.Configuration) {
	if pf, ok := cfg.(processFilter); ok {
		b.pid = pf.GetPid()
		b.comm = pf.GetComm()
	}
}

// findLibSSL locates the OpenSSL shared library to attach to.
func findLibSSL() (string, error) {
	candidates := []string{
		"/usr/lib/x86_64-linux-gnu/libssl.so.3",
		"/usr/lib/x86_64-linux-gnu/libssl.so.1.1",
		"/lib/x86_64-linux-gnu/libssl.so.3",
		"/lib/x86_64-linux-gnu/libssl.so.1.1",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("libssl not found in standard paths")
}

func (b *bpfImpl) Start(ctx context.Context, ch chan<- domain.Event) error {
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(bpfObj))
	if err != nil {
		return fmt.Errorf("tls probe: parse eBPF object: %w", err)
	}
	// Kernel-side filtering: write pid/comm into the filter_cfg map.
	if err := ebpfutil.ApplyProcessFilter(spec, b.pid, b.comm); err != nil {
		return fmt.Errorf("tls probe: apply process filter: %w", err)
	}
	// Section names do not imply program type with raw cilium/ebpf loading.
	for _, name := range []string{
		"BPF_UPROBE_TLS_SSLWRITE",
		"BPF_UPROBE_TLS_SSLREAD_ENTRY",
		"BPF_URETPROBE_TLS_SSLREAD_EXIT",
	} {
		prog, ok := spec.Programs[name]
		if !ok {
			return fmt.Errorf("tls probe: program %s not found in object", name)
		}
		prog.Type = ebpf.Kprobe
	}

	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return fmt.Errorf("tls probe: load into kernel (are you root?): %w", err)
	}
	b.coll = coll

	libssl, err := findLibSSL()
	if err != nil {
		coll.Close()
		return err
	}
	exe, err := link.OpenExecutable(libssl)
	if err != nil {
		coll.Close()
		return fmt.Errorf("tls probe: open %s: %w", libssl, err)
	}

	// SSL_write: entry uprobe (plaintext present before encryption).
	lw, err := exe.Uprobe("SSL_write", coll.Programs["BPF_UPROBE_TLS_SSLWRITE"], nil)
	if err != nil {
		coll.Close()
		return fmt.Errorf("tls probe: uprobe SSL_write: %w", err)
	}
	b.links = append(b.links, lw)

	// SSL_read: entry uprobe saves the buffer, return uprobe reads it back.
	lre, err := exe.Uprobe("SSL_read", coll.Programs["BPF_UPROBE_TLS_SSLREAD_ENTRY"], nil)
	if err != nil {
		b.closeLinks()
		coll.Close()
		return fmt.Errorf("tls probe: uprobe SSL_read entry: %w", err)
	}
	b.links = append(b.links, lre)

	lrx, err := exe.Uretprobe("SSL_read", coll.Programs["BPF_URETPROBE_TLS_SSLREAD_EXIT"], nil)
	if err != nil {
		b.closeLinks()
		coll.Close()
		return fmt.Errorf("tls probe: uretprobe SSL_read exit: %w", err)
	}
	b.links = append(b.links, lrx)

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		b.closeLinks() // release the already-attached uprobes
		coll.Close()
		return fmt.Errorf("tls probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	// All fallible work is done: from here the reader guarantees finish().
	runCtx := b.run.Begin(ctx)
	go b.readLoop(runCtx, rd, ch)

	fmt.Fprintf(stdErr, "[tls] attached uprobes to %s: SSL_write + SSL_read (comm %q, pid %d)\n", libssl, b.comm, b.pid)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer b.run.Finish(ch)
	// struct tls_event { u32 pid; u32 len; u32 dir; char comm[16]; char data[512]; }
	const commOff, dataOff = 12, 28
	sampleLen := dataOff + maxData
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		rec, err := rd.Read()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				fmt.Fprintf(stdErr, "[tls] ringbuf read: %v\n", err)
				continue
			}
		}
		if len(rec.RawSample) < sampleLen {
			continue
		}
		pid := binary.LittleEndian.Uint32(rec.RawSample[0:4])
		length := binary.LittleEndian.Uint32(rec.RawSample[4:8])
		dir := binary.LittleEndian.Uint32(rec.RawSample[8:12])
		comm := strings.TrimRight(string(rec.RawSample[commOff:dataOff]), "\x00")
		if int(length) > maxData {
			length = maxData
		}
		payload := strings.TrimRight(string(rec.RawSample[dataOff:dataOff+int(length)]), "\x00")

		select {
		case ch <- &Event{at: time.Now(), pid: pid, comm: comm, direction: dir, payload: payload}:
		case <-ctx.Done():
			return
		}
	}
}

// Stop cancels the run, closes the reader to unblock a parked ringbuf.Read,
// and waits for the reader to exit: when Stop returns, IsRunning is false
// and Events() is closed. A second Stop is a no-op through the closed done
// channel.
func (b *bpfImpl) Stop(ctx context.Context) error {
	b.run.Stop(func() {
		if b.rd != nil {
			_ = b.rd.Close() // wakes Read; a second Close returns ErrClosed, ignored
		}
	})
	return nil
}

func (b *bpfImpl) closeLinks() {
	for _, l := range b.links {
		_ = l.Close()
	}
	b.links = nil
}

func (b *bpfImpl) Close() error {
	b.closeLinks()
	if b.rd != nil {
		_ = b.rd.Close()
	}
	if b.coll != nil {
		b.coll.Close()
	}
	return nil
}

func (b *bpfImpl) IsRunning() bool { return b.run.IsRunning() }
