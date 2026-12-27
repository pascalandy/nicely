package client

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// intake.toml: sha256sum -c and --strict -c. Check mismatches first even
// when the same list contains unreadable or malformed entries.
type mapping struct {
	job, pattern string
	code         contract.Code
	key          string
}

var diagnostics = []mapping{
	// intake.toml: gzip and bzip2 warn about trailing bytes at different exits.
	{"gzip", "decompression OK, trailing garbage ignored", "FILE_INPUT", "input"},
	{"bzip2", "trailing garbage after EOF ignored", "FILE_INPUT", "input"},
	{"check", "did NOT match", "FILE_MISMATCH", "mismatch"},
	{"check", "improperly formatted", "FILE_LIST", "list"},
	{"check", "no properly formatted checksum lines found", "FILE_LIST", "list"},
	{"check", "could not be read", "FILE_LIST", "list"},
	// intake.toml: file -zb with and without -S prints these on stdout.
	{"inside", "Fork is required", contract.Runtime, ""},
	{"inside", "ERROR:[", "FILE_INPUT", "input"},
}

func diagnostic(job, text string) *mapping {
	for _, d := range diagnostics {
		if d.job == job && strings.Contains(text, d.pattern) {
			return &d
		}
	}
	return nil
}

// file -z only samples the stream. Select the full test by signature,
// including for renamed files, and leave other formats to file.
func integrity(ctx context.Context, call provider.Call, p wrap.Program) *contract.Outcome {
	f, err := os.Open(p.Input)
	if err != nil {
		return reject(call, "FILE_INPUT", "input")
	}
	var header [6]byte
	n, err := io.ReadFull(f, header[:])
	closeErr := f.Close()
	if closeErr != nil || (err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF)) {
		return reject(call, "FILE_INPUT", "input")
	}
	for _, format := range []struct {
		magic, name string
		invalid     int
	}{
		{"\x1f\x8b", "gzip", 1}, {"BZh", "bzip2", 2}, {"\xfd7zXZ\x00", "xz", 1},
	} {
		if !strings.HasPrefix(string(header[:n]), format.magic) {
			continue
		}
		p.Name = format.name
		p.Args = []string{"-t", "--", platform.FileArg(p.Input)}
		end, bad := wrap.Exec(ctx, call, p)
		if bad != nil {
			return bad
		}
		if d := diagnostic(format.name, string(end.Stderr)); d != nil {
			return reject(call, d.code, d.key)
		}
		if end.Exit == format.invalid {
			return reject(call, "FILE_INPUT", "input")
		}
		if end.Exit != 0 {
			out := end.Failed()
			return &out
		}
		break
	}
	return nil
}
