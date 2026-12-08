package mysql

import "testing"

func TestDecodePacket(t *testing.T) {
	cases := []struct {
		name    string
		in      []byte
		command string
		text    string
	}{
		{
			name:    "query",
			in:      packet(comQuery, "SELECT 1"),
			command: "COM_QUERY",
			text:    "SELECT 1",
		},
		{
			name:    "ping has no body",
			in:      packet(comPing, ""),
			command: "COM_PING",
			text:    "",
		},
		{
			name:    "unknown command",
			in:      packet(0x7f, ""),
			command: "COM_0x7f",
			text:    "",
		},
		{
			name:    "short buffer",
			in:      []byte{1, 2},
			command: "incomplete",
			text:    "",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd, text := DecodePacket(c.in)
			if cmd != c.command {
				t.Errorf("command = %q, want %q", cmd, c.command)
			}
			if text != c.text {
				t.Errorf("text = %q, want %q", text, c.text)
			}
		})
	}
}

func TestDecodePacketTruncatesToDeclaredLength(t *testing.T) {
	// Header claims a 4-byte payload (command + 3 chars) but more bytes follow.
	p := []byte{4, 0, 0, 0, comQuery, 'a', 'b', 'c', 'X', 'Y'}
	_, text := DecodePacket(p)
	if text != "abc" {
		t.Fatalf("text = %q, want abc", text)
	}
}

func TestEventFields(t *testing.T) {
	e := &Event{payload: packet(comQuery, "SELECT 2")}
	f := e.Fields()
	if f["command"] != "COM_QUERY" || f["query"] != "SELECT 2" {
		t.Fatalf("unexpected fields: %+v", f)
	}
}
