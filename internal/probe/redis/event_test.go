package redis

import "testing"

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

func TestEventFields(t *testing.T) {
	e := &Event{payload: "*1\r\n$4\r\nping\r\n"}
	f := e.Fields()
	if f["command"] != "ping" {
		t.Fatalf("command = %v, want ping", f["command"])
	}
}
