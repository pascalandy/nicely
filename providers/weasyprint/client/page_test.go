package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.html")
	for text, want := range map[string]string{
		"<p>é":                               "--encoding=utf-8",
		"<p>\xe9":                            "",
		"<META content='x; CHARSET=l1'><p>é": "",
		"<meta name=a><p charset=x>":         "--encoding=utf-8",
		"\xff\xfe<\x00p\x00":                 "",
		"\xfe\xff\x00<":                      "",
		"":                                   "empty",
		" \n":                                "empty",
		"a\x00b":                             "binary",
		"%PDF-1.7\n":                         "binary",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		args, err := pageEncoding(path)
		got := strings.Join(args, " ")
		var page *PageError
		if errors.As(err, &page) {
			got = page.Cause
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
