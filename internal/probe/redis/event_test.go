package redis

import "testing"

func TestDecodeRESP(t *testing.T) {
	cases := []struct{ in, want string }{
		{"*2\r\n$4\r\nping\r\n", "ping"},
		{"*3\r\n$3\r\nset\r\n$1\r\nk\r\n$1\r\nv\r\n", "set k v"},
		{"*4\r\n$4\r\nlpush\r\n$4\r\njobs\r\n$5\r\nbuild\r\n$4\r\ntest\r\n", "lpush jobs build test"},
		{"+OK\r\n", "+OK\r\n"},
	}
	for _, c := range cases {
		if got := DecodeRESP(c.in); got != c.want {
			t.Errorf("DecodeRESP(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEventFields(t *testing.T) {
	e := &Event{payload: "*2\r\n$4\r\nping\r\n"}
	f := e.Fields()
	if f["command"] != "ping" {
		t.Fatalf("command = %v, want ping", f["command"])
	}
}
