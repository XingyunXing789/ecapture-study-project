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
)

//go:embed tls_bpf.o
var bpfObj []byte

var stdErr = os.Stderr

const maxData = 512 // must match MAX_DATA in kern/tls_kern.c

// bpfImpl attaches a uprobe to libssl's SSL_write and streams plaintext.
type bpfImpl struct {
	coll    *ebpf.Collection
	upLink  link.Link
	rd      *ringbuf.Reader
	cancel  context.CancelFunc
	running bool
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
	if prog, ok := spec.Programs["BPF_UPROBE_TLS_SSLWRITE"]; ok {
		prog.Type = ebpf.Kprobe
	} else {
		return fmt.Errorf("tls probe: program BPF_UPROBE_TLS_SSLWRITE not found in object")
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
	up, err := exe.Uprobe("SSL_write", coll.Programs["BPF_UPROBE_TLS_SSLWRITE"], nil)
	if err != nil {
		coll.Close()
		return fmt.Errorf("tls probe: uprobe SSL_write: %w", err)
	}
	b.upLink = up

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		coll.Close()
		return fmt.Errorf("tls probe: ringbuf reader: %w", err)
	}
	b.rd = rd

	runCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.running = true
	go b.readLoop(runCtx, rd, ch)

	fmt.Fprintf(stdErr, "[tls] attached uprobe to %s:SSL_write\n", libssl)
	return nil
}

func (b *bpfImpl) readLoop(ctx context.Context, rd *ringbuf.Reader, ch chan<- domain.Event) {
	defer func() { b.running = false }()
	// struct tls_event { u32 pid; u32 len; char comm[16]; char data[512]; }
	const commOff, dataOff = 8, 24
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
		comm := strings.TrimRight(string(rec.RawSample[commOff:dataOff]), "\x00")
		payload := strings.TrimRight(string(rec.RawSample[dataOff:dataOff+int(length)]), "\x00")

		select {
		case ch <- &Event{at: time.Now(), pid: pid, comm: comm, payload: payload}:
		case <-ctx.Done():
			return
		}
	}
}

func (b *bpfImpl) Stop(ctx context.Context) error {
	if b.cancel != nil {
		b.cancel()
	}
	return nil
}

func (b *bpfImpl) Close() error {
	if b.upLink != nil {
		_ = b.upLink.Close()
	}
	if b.rd != nil {
		_ = b.rd.Close()
	}
	if b.coll != nil {
		b.coll.Close()
	}
	return nil
}

func (b *bpfImpl) IsRunning() bool { return b.running }
