// pcapng.go implements a pcapng (wireshark-openable) encoder for captured
// TLS plaintext. Each event becomes one IPv4/TCP packet whose payload is the
// captured plaintext, using link type DLT_RAW (packets begin with an IPv4
// header) — the same representation upstream uses for its pcapng output.
package output

import (
	"encoding/binary"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

const (
	linkTypeRaw  = 101 // DLT_RAW: packets start with a raw IP header
	blockTypeSHB = 0x0A0D0D0A
	blockTypeIDB = 0x00000001
	blockTypeEPB = 0x00000006
	// An IPv4 datagram's total length is a 16-bit field; with a fixed
	// 20-byte IPv4 header and 20-byte TCP header, at most 65495 payload
	// bytes fit in one frame.
	maxIPv4Payload = 65535 - 40
)

// PcapngEncoder writes a section header and interface description once, then
// one enhanced packet block per event.
type PcapngEncoder struct {
	wroteHeader bool
	seqOut      uint32
	seqIn       uint32
}

func (e *PcapngEncoder) Encode(event domain.Event) ([]byte, error) {
	var out []byte
	if !e.wroteHeader {
		out = append(out, sectionHeaderBlock()...)
		out = append(out, interfaceDescriptionBlock()...)
		e.wroteHeader = true
	}

	payload := eventPayload(event)
	outbound := streamDirection(event) != "in"

	var seq *uint32
	if outbound {
		seq = &e.seqOut
	} else {
		seq = &e.seqIn
	}
	// A single IPv4 datagram can carry at most maxIPv4Payload bytes. Split
	// larger plaintext events into consecutive frames with contiguous TCP
	// sequence numbers so Wireshark can still reassemble the full stream.
	// The loop runs at least once so an empty payload emits one empty frame.
	ts := event.Time()
	for offset := 0; ; {
		chunk := payload[offset:]
		if len(chunk) > maxIPv4Payload {
			chunk = chunk[:maxIPv4Payload]
		}
		frame := ipv4TCPFrame(chunk, outbound, *seq)
		*seq += uint32(len(chunk))
		out = append(out, enhancedPacketBlock(ts, frame)...)
		offset += len(chunk)
		if offset >= len(payload) {
			break
		}
	}

	return out, nil
}

// eventPayload uses the typed stream contract when the event provides one,
// falling back to the text form for events that are not plaintext chunks.
func eventPayload(event domain.Event) []byte {
	if c, ok := event.(domain.StreamChunk); ok {
		return c.Payload()
	}
	return []byte(event.String())
}

// streamDirection reports the capture direction, defaulting to outbound.
func streamDirection(event domain.Event) string {
	if c, ok := event.(domain.StreamChunk); ok {
		return c.Direction()
	}
	return "out"
}

// sectionHeaderBlock is the mandatory 28-byte pcapng file header.
func sectionHeaderBlock() []byte {
	b := make([]byte, 28)
	binary.LittleEndian.PutUint32(b[0:4], blockTypeSHB)
	binary.LittleEndian.PutUint32(b[4:8], 28)
	binary.LittleEndian.PutUint32(b[8:12], 0x1A2B3C4D)  // byte-order magic
	binary.LittleEndian.PutUint16(b[12:14], 1)          // major version
	binary.LittleEndian.PutUint16(b[14:16], 0)          // minor version
	binary.LittleEndian.PutUint64(b[16:24], ^uint64(0)) // section length: unknown
	binary.LittleEndian.PutUint32(b[24:28], 28)
	return b
}

// interfaceDescriptionBlock declares one interface: DLT_RAW, unlimited snaplen.
// It carries no if_tsresol option, so pcapng's default 10^-6 resolution applies.
func interfaceDescriptionBlock() []byte {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint32(b[0:4], blockTypeIDB)
	binary.LittleEndian.PutUint32(b[4:8], 20)
	binary.LittleEndian.PutUint16(b[8:10], linkTypeRaw)
	binary.LittleEndian.PutUint16(b[10:12], 0) // reserved
	binary.LittleEndian.PutUint32(b[12:16], 0) // snaplen 0 = unlimited
	binary.LittleEndian.PutUint32(b[16:20], 20)
	return b
}

// enhancedPacketBlock wraps one frame with a microsecond timestamp.
// The EPB fields are the high and low halves of one 64-bit count of time
// units since the epoch, not a seconds/microseconds pair as in classic pcap.
func enhancedPacketBlock(ts time.Time, pkt []byte) []byte {
	pad := (4 - len(pkt)%4) % 4
	total := 32 + len(pkt) + pad
	b := make([]byte, total)

	micros := ts.UnixMicro()
	if micros < 0 {
		micros = 0 // pcapng timestamps are unsigned; clamp pre-epoch events.
	}
	stamp := uint64(micros)

	binary.LittleEndian.PutUint32(b[0:4], blockTypeEPB)
	binary.LittleEndian.PutUint32(b[4:8], uint32(total))
	binary.LittleEndian.PutUint32(b[8:12], 0) // interface id
	binary.LittleEndian.PutUint32(b[12:16], uint32(stamp>>32))
	binary.LittleEndian.PutUint32(b[16:20], uint32(stamp))
	binary.LittleEndian.PutUint32(b[20:24], uint32(len(pkt)))
	binary.LittleEndian.PutUint32(b[24:28], uint32(len(pkt)))
	copy(b[28:], pkt)
	binary.LittleEndian.PutUint32(b[total-4:], uint32(total))
	return b
}

// ipv4TCPFrame builds a minimal 127.0.0.1 <-> 127.0.0.1 TCP frame carrying
// the payload. Ports follow the direction (outbound: client -> 443).
// The caller must split larger payloads to at most maxIPv4Payload bytes so
// the IPv4 total length and TCP pseudo-header length fit in 16-bit fields.
func ipv4TCPFrame(payload []byte, outbound bool, seq uint32) []byte {
	const hdrLen = 20 + 20
	total := hdrLen + len(payload)
	b := make([]byte, total)

	// IPv4 header.
	b[0] = 0x45 // version 4, header length 5 words
	b[1] = 0    // DSCP/ECN
	binary.BigEndian.PutUint16(b[2:4], uint16(total))
	binary.BigEndian.PutUint16(b[4:6], 0)      // identification
	binary.BigEndian.PutUint16(b[6:8], 0x4000) // don't fragment
	b[8] = 64                                  // TTL
	b[9] = 6                                   // protocol TCP
	copy(b[12:16], []byte{127, 0, 0, 1})       // source
	copy(b[16:20], []byte{127, 0, 0, 1})       // destination
	binary.BigEndian.PutUint16(b[10:12], onesComplementChecksum(b[0:20]))

	// TCP header.
	t := b[20:]
	var sport, dport uint16 = 52311, 443
	if !outbound {
		sport, dport = 443, 52311
	}
	binary.BigEndian.PutUint16(t[0:2], sport)
	binary.BigEndian.PutUint16(t[2:4], dport)
	binary.BigEndian.PutUint32(t[4:8], seq)
	binary.BigEndian.PutUint32(t[8:12], 0)      // acknowledgment
	t[12] = 0x50                                // data offset 5 words
	t[13] = 0x18                                // PSH | ACK
	binary.BigEndian.PutUint16(t[14:16], 65535) // window

	copy(t[20:], payload)
	// RFC 793 requires a TCP checksum over the IPv4 pseudo-header and the
	// entire TCP segment. Leaving it zero makes Wireshark mark the frame
	// invalid and can prevent TCP stream reassembly of the captured plaintext.
	pseudo := make([]byte, 12+len(t))
	copy(pseudo[0:8], b[12:20]) // IPv4 source and destination addresses
	pseudo[9] = 6               // protocol: TCP
	binary.BigEndian.PutUint16(pseudo[10:12], uint16(len(t)))
	copy(pseudo[12:], t)
	binary.BigEndian.PutUint16(t[16:18], onesComplementChecksum(pseudo))
	return b
}

// onesComplementChecksum implements the RFC 1071 one's-complement sum used by
// both the IPv4 header checksum and the TCP pseudo-header checksum.
func onesComplementChecksum(hdr []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(hdr); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(hdr[i : i+2]))
	}
	if len(hdr)%2 == 1 {
		sum += uint32(hdr[len(hdr)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

// Ensure the encoder satisfies the interface at compile time.
var _ Encoder = (*PcapngEncoder)(nil)
