package output

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

type tlsStub struct {
	dir     string
	payload string
	at      time.Time
}

func (e *tlsStub) Type() string    { return "tls" }
func (e *tlsStub) Time() time.Time { return e.at }
func (e *tlsStub) Source() string  { return "pid 1 curl (out)" }
func (e *tlsStub) String() string  { return e.payload }
func (e *tlsStub) Fields() map[string]any {
	return map[string]any{"direction": e.dir, "payload": e.payload}
}

// StreamChunk is the typed contract pcapng relies on; no field-name lookups.
func (e *tlsStub) Payload() []byte   { return []byte(e.payload) }
func (e *tlsStub) Direction() string { return e.dir }

func TestPcapngHeaderWrittenOnce(t *testing.T) {
	enc := &PcapngEncoder{}
	at := time.Date(2026, 12, 8, 10, 30, 0, 500000000, time.UTC)

	first, err := enc.Encode(&tlsStub{dir: "out", payload: "GET / HTTP/1.1\r\n\r\n", at: at})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	// Section header block magic, little-endian.
	if got := binary.LittleEndian.Uint32(first[0:4]); got != blockTypeSHB {
		t.Fatalf("first block magic = %#x, want %#x", got, blockTypeSHB)
	}
	// Interface description block follows at offset 28.
	if got := binary.LittleEndian.Uint32(first[28:32]); got != blockTypeIDB {
		t.Fatalf("second block type = %#x, want IDB", got)
	}
	if got := binary.LittleEndian.Uint16(first[36:38]); got != linkTypeRaw {
		t.Fatalf("link type = %d, want %d", got, linkTypeRaw)
	}
	// Enhanced packet block starts at 48.
	if got := binary.LittleEndian.Uint32(first[48:52]); got != blockTypeEPB {
		t.Fatalf("third block type = %#x, want EPB", got)
	}

	second, err := enc.Encode(&tlsStub{dir: "in", payload: "OK", at: at})
	if err != nil {
		t.Fatalf("second encode: %v", err)
	}
	// No repeated section/interface headers.
	if got := binary.LittleEndian.Uint32(second[0:4]); got != blockTypeEPB {
		t.Fatalf("second event should start with EPB, got %#x", got)
	}
}

// The IDB declares no if_tsresol option, so the default resolution is
// 10^-6: an EPB timestamp is one 64-bit microsecond count split into
// high and low 32-bit words, not a seconds/microseconds pair.
func TestPcapngTimestampUsesMicroseconds(t *testing.T) {
	at := time.Date(2026, 12, 21, 11, 0, 0, 123456000, time.UTC)
	enc := &PcapngEncoder{}
	out, err := enc.Encode(&tlsStub{dir: "out", payload: "GET", at: at})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	epb := out[48:]
	high := binary.LittleEndian.Uint32(epb[12:16])
	low := binary.LittleEndian.Uint32(epb[16:20])
	got := uint64(high)<<32 | uint64(low)
	want := uint64(at.UnixMicro())
	if got != want {
		t.Fatalf("timestamp = %d microseconds, want %d", got, want)
	}

	// A pre-epoch event must not wrap into a far-future timestamp.
	preEpoch := &PcapngEncoder{}
	out, err = preEpoch.Encode(&tlsStub{dir: "out", payload: "GET", at: time.Unix(-1, 500000000)})
	if err != nil {
		t.Fatalf("encode pre-epoch: %v", err)
	}
	epb = out[48:]
	got = uint64(binary.LittleEndian.Uint32(epb[12:16]))<<32 |
		uint64(binary.LittleEndian.Uint32(epb[16:20]))
	if got != 0 {
		t.Fatalf("pre-epoch timestamp = %d microseconds, want 0", got)
	}
}

func TestPcapngPacketCarriesPayload(t *testing.T) {
	enc := &PcapngEncoder{}
	payload := "hello-plaintext"
	out, err := enc.Encode(&tlsStub{dir: "out", payload: payload, at: time.Unix(0, 0)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(out), payload) {
		t.Fatal("payload bytes missing from pcapng output")
	}
	// Verify the IPv4 header inside the packet block: version 4, proto TCP.
	epb := out[48:]
	caplen := binary.LittleEndian.Uint32(epb[20:24])
	pkt := epb[28 : 28+caplen]
	if pkt[0] != 0x45 {
		t.Fatalf("IPv4 version/IHL = %#x, want 0x45", pkt[0])
	}
	if pkt[9] != 6 {
		t.Fatalf("IP protocol = %d, want 6 (TCP)", pkt[9])
	}
	wantLen := uint16(40 + len(payload))
	if got := binary.BigEndian.Uint16(pkt[2:4]); got != wantLen {
		t.Fatalf("IP total length = %d, want %d", got, wantLen)
	}
}

func TestPcapngDirectionSetsPorts(t *testing.T) {
	enc := &PcapngEncoder{}
	out, err := enc.Encode(&tlsStub{dir: "in", payload: "x", at: time.Unix(0, 0)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	epb := out[48:]
	caplen := binary.LittleEndian.Uint32(epb[20:24])
	pkt := epb[28 : 28+caplen]
	if got := binary.BigEndian.Uint16(pkt[20:22]); got != 443 {
		t.Fatalf("inbound source port = %d, want 443", got)
	}
}

// plainStub implements only domain.Event, with no typed stream contract.
type plainStub struct{ at time.Time }

func (e *plainStub) Type() string           { return "bash" }
func (e *plainStub) Time() time.Time        { return e.at }
func (e *plainStub) Source() string         { return "pid 1 bash" }
func (e *plainStub) String() string         { return "echo hi" }
func (e *plainStub) Fields() map[string]any { return nil }

func TestPcapngFallsBackToTextForNonStreamEvents(t *testing.T) {
	enc := &PcapngEncoder{}
	out, err := enc.Encode(&plainStub{at: time.Unix(0, 0)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(out), "echo hi") {
		t.Fatal("fallback text missing from pcapng output")
	}
}

// verifyChecksum is the RFC 1071 verification property: summing all 16-bit
// words of a segment whose checksum field is correct yields 0xffff.
func verifyChecksum(words []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(words); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(words[i : i+2]))
	}
	if len(words)%2 == 1 {
		sum += uint32(words[len(words)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return uint16(sum)
}

// A TCP segment with checksum 0 is rejected by Wireshark's TCP analysis, so
// follow-stream cannot reassemble the captured plaintext. The IPv4/TCP frames
// must carry a valid RFC 1071 checksum over the pseudo-header and segment.
func TestPcapngTCPChecksumIsValid(t *testing.T) {
	for _, dir := range []string{"out", "in"} {
		t.Run(dir, func(t *testing.T) {
			enc := &PcapngEncoder{}
			payload := "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"
			out, err := enc.Encode(&tlsStub{dir: dir, payload: payload, at: time.Unix(0, 0)})
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			epb := out[48:]
			caplen := binary.LittleEndian.Uint32(epb[20:24])
			pkt := epb[28 : 28+caplen]

			if got := verifyChecksum(pkt[0:20]); got != 0xffff {
				t.Fatalf("IPv4 header checksum = %#x, want 0xffff", got)
			}
			if got := binary.BigEndian.Uint16(pkt[36:38]); got == 0 {
				t.Fatal("TCP checksum is zero; Wireshark will reject the frame")
			}

			segments := make([]byte, 12+len(pkt[20:]))
			copy(segments[0:8], pkt[12:20]) // IPv4 source and destination
			segments[9] = 6                 // TCP protocol
			binary.BigEndian.PutUint16(segments[10:12], uint16(len(pkt[20:])))
			copy(segments[12:], pkt[20:])
			if got := verifyChecksum(segments); got != 0xffff {
				t.Fatalf("TCP pseudo-header checksum = %#x, want 0xffff", got)
			}
		})
	}
}

// An IPv4 datagram has a 16-bit total length field, so a single synthesized
// frame cannot carry more than 65535 - 40 bytes of payload. Large plaintext
// events must be split into multiple valid IPv4/TCP frames with contiguous
// sequence numbers, otherwise uint16(total) wraps and Wireshark drops the
// frame (or misparses its header and TCP checksum).
func TestPcapngSplitsOversizedPayloadIntoValidFrames(t *testing.T) {
	payload := strings.Repeat("ABCD", 2*maxIPv4Payload/4+31) // > 2 * maxIPv4Payload
	enc := &PcapngEncoder{}
	out, err := enc.Encode(&tlsStub{dir: "out", payload: payload, at: time.Unix(0, 0)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	wantChunks := (len(payload) + maxIPv4Payload - 1) / maxIPv4Payload
	if wantChunks < 3 {
		t.Fatalf("test payload too small to exercise splitting: %d", len(payload))
	}

	offset := 48 // SHB (28) + IDB (20)
	var reassembled strings.Builder
	var seq uint32
	for i := 0; i < wantChunks; i++ {
		if binary.LittleEndian.Uint32(out[offset:offset+4]) != blockTypeEPB {
			t.Fatalf("chunk #%d: expected EPB at offset %d, got %#x", i, offset,
				binary.LittleEndian.Uint32(out[offset:offset+4]))
		}
		total := int(binary.LittleEndian.Uint32(out[offset+4 : offset+8]))
		if total < 32 || offset+total > len(out) {
			t.Fatalf("chunk #%d: invalid EPB length %d", i, total)
		}
		if got := binary.LittleEndian.Uint32(out[offset+total-4 : offset+total]); got != uint32(total) {
			t.Fatalf("chunk #%d: trailing block length = %d, want %d", i, got, total)
		}
		caplen := int(binary.LittleEndian.Uint32(out[offset+20 : offset+24]))
		pkt := out[offset+28 : offset+28+caplen]
		ipLen := int(binary.BigEndian.Uint16(pkt[2:4]))
		if ipLen != len(pkt) || ipLen > 65535 {
			t.Fatalf("chunk #%d: IPv4 total length = %d, packet size = %d (must match and fit uint16)",
				i, ipLen, len(pkt))
		}
		if got := verifyChecksum(pkt[0:20]); got != 0xffff {
			t.Fatalf("chunk #%d: IPv4 header checksum = %#x, want 0xffff", i, got)
		}
		if got := binary.BigEndian.Uint32(pkt[20+4 : 20+8]); got != seq {
			t.Fatalf("chunk #%d: TCP seq = %d, want %d", i, got, seq)
		}

		segments := make([]byte, 12+len(pkt[20:]))
		copy(segments[0:8], pkt[12:20])
		segments[9] = 6
		binary.BigEndian.PutUint16(segments[10:12], uint16(len(pkt[20:])))
		copy(segments[12:], pkt[20:])
		if got := verifyChecksum(segments); got != 0xffff {
			t.Fatalf("chunk #%d: TCP pseudo-header checksum = %#x, want 0xffff", i, got)
		}

		chunk := pkt[40:]
		if len(chunk) > maxIPv4Payload {
			t.Fatalf("chunk #%d: payload %d bytes exceeds per-frame cap %d", i, len(chunk), maxIPv4Payload)
		}
		reassembled.Write(chunk)
		seq += uint32(len(chunk))
		offset += total
	}
	if offset != len(out) {
		t.Fatalf("trailing bytes after %d frames: %d extra bytes", wantChunks, len(out)-offset)
	}
	if reassembled.String() != payload {
		t.Fatalf("reassembled payload length = %d, want %d", reassembled.Len(), len(payload))
	}

	// The next event on the same encoder must continue the outbound sequence,
	// not restart from zero.
	next, err := enc.Encode(&tlsStub{dir: "out", payload: "tail", at: time.Unix(0, 0)})
	if err != nil {
		t.Fatalf("encode next event: %v", err)
	}
	epb := next[0:]
	if got := binary.BigEndian.Uint32(epb[28+20+4 : 28+20+8]); got != seq {
		t.Fatalf("next event TCP seq = %d, want %d (continuation)", got, seq)
	}
}
