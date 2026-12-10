package client

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestFileArgDistinguishesQPDFUsagePrefixes(t *testing.T) {
	for _, path := range []string{
		"parsing numeric range.pdf", "page label spec: a.pdf", "invalid parameter.pdf",
		"unrecognized argument.pdf", "input file and output file are the same.pdf",
	} {
		t.Run(path, func(t *testing.T) {
			stderr := "qpdf: " + fileArg(path) + " (encryption dictionary, offset 430): unsupported encryption filter"
			_, err := mapExit(modeCheck, rawResult{exit: 2, stderr: []byte(stderr)})
			assertCode(t, err, string(contract.Runtime))
		})
	}
}

func TestFileArgKeepsExplicitPaths(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"", ""},
		{".", "."},
		{"/abs/input.pdf", "/abs/input.pdf"},
		{"./relative.pdf", "./relative.pdf"},
		{"../input.pdf", "../input.pdf"},
		{"nested/file.pdf", "./nested/file.pdf"},
		{"@input.pdf", "./@input.pdf"},
		{"-input.pdf", "./-input.pdf"},
	} {
		if got := fileArg(tc.path); got != tc.want {
			t.Errorf("fileArg(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}
