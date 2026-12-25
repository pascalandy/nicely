package mediainfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// packet makes one packet of a transport stream.
func packet(id int, start bool, body string) string {
	head := []byte{0x47, byte(id >> 8), byte(id), 0x10}
	if start {
		head[1] |= 0x40
	}
	return string(head) + body + strings.Repeat("\xff", 184-len(body))
}

// table makes the packet that lists programs. Program n has its table in stream 256 * n.
func table(programs ...byte) string {
	body := "\x00\x00\xb0" + string([]byte{byte(9 + 4*len(programs))}) + "\x00\x01\xc1\x00\x00"
	for _, n := range programs {
		body += string([]byte{0, n, 0xe0 | n, 0})
	}
	return packet(0, true, body+"\x01\x02\x03\x04")
}

func media(program int, n string) string { return packet(program<<8|1, true, n) }

func TestProgram(t *testing.T) {
	first, second := packet(256, true, "one"), packet(512, true, "two")
	input := media(1, "early") + table(1, 2) + first + second + media(1, "a") + media(2, "b") + media(1, "c") + "\x47\x00"
	whole := table(1) + first + media(1, "a") + media(1, "c")
	for name, tc := range map[string]struct {
		copied string
		ok     bool
	}{
		"whole":         {whole, true},
		"end is cut":    {table(1) + first + media(1, "a"), false},
		"middle is cut": {table(1) + first + media(1, "early") + media(1, "c"), false},
		"no stream":     {table(1) + first, false},
		"other program": {table(2) + second + media(2, "b"), false},
		"both programs": {table(1, 2) + first + second + media(1, "c"), false},
		"added packet":  {whole + strings.Repeat(media(1, "c"), 3), false},
		"empty":         {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, "")
			t.Setenv("KIND", "MPEG-TS")
			t.Setenv("COPY", writeFile(t, filepath.Join(t.TempDir(), "copy"), tc.copied))
			dir := t.TempDir()
			source := writeFile(t, filepath.Join(dir, "a.ts"), input)
			call := newCall(t, "program", flags{"program": "1"}, source, dir+"/x")
			v, data := run(t, call)
			raw, _ := os.ReadFile(dir + "/x")
			if tc.ok && (v.Exit != 0 || data["packets"] != int64(2) || data["skipped_packets"] != int64(1) || string(raw) != whole) {
				t.Errorf("%+v %v", v, data)
			}
			if !tc.ok && (v != failed || names(t, dir) != "a.ts") {
				t.Errorf("%+v %v %s", v, data, names(t, dir))
			}
		})
	}
	tool(t, "")
	t.Setenv("KIND", "MPEG-TS")
	dir := t.TempDir()
	call := newCall(t, "program", flags{"program": "3"}, writeFile(t, filepath.Join(dir, "a.ts"), input), dir+"/x")
	providertest.Refuses(t, Provider, call, refusal(client.CodeProgramNotFound), dir)
}
