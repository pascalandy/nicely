package client

import (
	"path/filepath"
	"testing"
)

func TestOpenQuote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in")
	for text, want := range map[string]bool{
		"a,b\n1,\"x\ny\"\n": false, "a,b\n1,\"x": true, "a,b\n1,\"x\"\"": true, "a,b\n1,\"x\"\"\"": false,
		"a\n5\" pipe": false, "\xef\xbb\xbf\"a": true, "": false, "a\n\"": true, "a\r\n\"x\"\r\n": false,
	} {
		put(t, path, text)
		if got, err := openQuote(path, ','); err != nil || got != want {
			t.Errorf("%q: got %v, %v", text, got, err)
		}
	}
	put(t, path, "a;b\n1;\"x")
	if got, _ := openQuote(path, ';'); !got {
		t.Error("the separator of the file does not count")
	}
}
