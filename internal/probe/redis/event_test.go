package redis

import (
	"fmt"
	"strings"
	"testing"
)

func TestDecodeRESP(t *testing.T) {
	cases := []struct{ in, want string }{
		{"*2\r\n$4\r\nping\r\n", "ping"},
		{"*3\r\n$3\r\nset\r\n$1\r\nk\r\n$1\r\nv\r\n", "set k v"},
		{"*4\r\n$5\r\nlpush\r\n$4\r\njobs\r\n$5\r\nbuild\r\n$4\r\ntest\r\n", "lpush jobs build test"},
		{"+OK\r\n", "+OK\r\n"},
		// Bulk strings are length-prefixed: values may contain CRLF or
		// RESP-looking text and must not be split on line endings.
		{"*2\r\n$8\r\nfoo\r\nbar\r\n$3\r\nbaz\r\n", "foo\r\nbar baz"},
		{"*1\r\n$8\r\n$4\r\nping\r\n", "$4\r\nping"},
		// An empty bulk string is a valid argument, not end of frame.
		{"*3\r\n$3\r\nset\r\n$0\r\n\r\n$5\r\nvalue\r\n", "set  value"},
		// Truncated captures keep the complete elements parsed so far.
		{"*2\r\n$4\r\nping\r\n", "ping"},
		// Malformed non-bulk framing is still shown verbatim.
		{"*2\r\n$3\r\nset\r\n:5\r\n", "*2\r\n$3\r\nset\r\n:5\r\n"},
	}
	for _, c := range cases {
		if got := DecodeRESP(c.in); got != c.want {
			t.Errorf("DecodeRESP(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A truncated or corrupt capture can declare an arbitrarily large array
// count. Preallocating from that untrusted number must not crash the process.
func TestDecodeRESPBoundsPreallocationOnHugeCount(t *testing.T) {
	in := "*99999999999\r\n$4\r\nping\r\n"
	if got := DecodeRESP(in); got != "ping" {
		t.Fatalf("DecodeRESP(huge count) = %q, want %q", got, "ping")
	}
}

// Arguments beyond the initial preallocation cap must still be decoded in
// full (the slice simply grows as real elements are parsed).
func TestDecodeRESPMoreArgumentsThanPreallocCap(t *testing.T) {
	const n = 100
	var frame string
	want := make([]string, 0, n)
	for i := 0; i < n; i++ {
		arg := fmt.Sprintf("arg%d", i)
		frame += fmt.Sprintf("$%d\r\n%s\r\n", len(arg), arg)
		want = append(want, arg)
	}
	in := fmt.Sprintf("*%d\r\n%s", n, frame)
	if got := DecodeRESP(in); got != strings.Join(want, " ") {
		t.Fatalf("DecodeRESP with %d args = %q, want %q", n, got, strings.Join(want, " "))
	}
}

func TestEventFields(t *testing.T) {
	e := &Event{payload: "*1\r\n$4\r\nping\r\n"}
	f := e.Fields()
	if f["command"] != "ping" {
		t.Fatalf("command = %v, want ping", f["command"])
	}
}
