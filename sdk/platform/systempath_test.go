package platform

import (
	"runtime"
	"testing"
)

func TestSystemPath(t *testing.T) {
	for _, path := range []string{"/var", "/var/folders/link", "/tmp", "/tmp/link/file"} {
		want := path
		if runtime.GOOS == "darwin" {
			want = "/private" + path
		}
		if got := SystemPath(path); got != want {
			t.Errorf("SystemPath(%q) = %q, want %q", path, got, want)
		}
	}
	for _, path := range []string{"/tmpfile", "/variant", "/private/tmp", "tmp/file"} {
		if got := SystemPath(path); got != path {
			t.Errorf("SystemPath(%q) changed to %q", path, got)
		}
	}
}
