package client

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	hash := strings.Repeat("a", 64)
	for _, tc := range []struct{ job, raw, want string }{
		{"sum", hash + "  sample", hash},
		{"sum", "\\" + hash + "  sample\\n", hash},
		{"sum", hash, ""},
		{"sum", strings.Repeat("z", 64) + "  sample", ""},
		{"mime", "text/plain", "text/plain"},
		{"mime", "text/plain; charset=utf-8", ""},
		{"check", "a: OK\nb: OK", "a: OK\nb: OK"},
		{"check", "a: OK\nb: FAILED", ""},
		{"inside", "Fork is required to uncompress, but disabled", ""},
		{"encoding", "us-ascii\nextra", ""},
		{"identify", "", ""},
	} {
		got, ok := decode(tc.job, tc.raw)
		if ok != (tc.want != "") || ok && got != tc.want {
			t.Errorf("%s %q returned %q, %v", tc.job, tc.raw, got, ok)
		}
	}
}
