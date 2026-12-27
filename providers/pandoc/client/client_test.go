package client

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/wrap"
)

func TestLocalOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("-note", []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := wrap.Program{Env: map[string]string{}}
	if !prepare(&p, "convert", "-note", nil) || !strings.HasPrefix(p.Args[4], "./") || p.Args[0] != "--sandbox" {
		t.Fatal(p.Args)
	}
	for _, tt := range []struct{ op, arg, to string }{
		{"convert", "missing/../-note", "html"},
		{"convert", "-note", "pdf"},
		{"convert", "-note", "docx+smart"},
		{"convert", "-note", "markdown+evil.lua"},
		{"convert", "-note", "evil.lua"},
		{"media", "-", ""},
		{"lua", "os.execute('id')", ""},
		{"lua", "1..2", ""},
		{"data", "../file", ""},
		{"style", "a.theme", ""},
	} {
		if prepare(&p, tt.op, tt.arg, map[string]string{"to": tt.to}) {
			t.Fatal(tt)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, tt := range []struct{ op, good, bad string }{
		{"media", `[{"name":"dot","mime":"image/png","hex":"00"}]`, `[{"name":"dot","mime":"image/png","hex":"0"}]`},
		{"style", `{"text-styles":{"Alert":{}}}`, `{}`},
		{"lua", "3\n", "NaN"},
		{"arguments", "-\na\n", "a\n"},
		{"extensions", "+foo\n", "foo\n"},
		{"convert", "hello", "\xff"},
		{"inputs", "html\n", "html"},
		{"template", "$body$", ""},
	} {
		if _, ok := decode(tt.op, "a", tt.good); !ok {
			t.Fatal(tt)
		}
		if _, ok := decode(tt.op, "a", tt.bad); ok {
			t.Fatal(tt)
		}
	}
}
