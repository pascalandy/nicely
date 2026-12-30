package keepassxc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func validKDBX4() []byte {
	var hdr bytes.Buffer
	hdr.WriteString("\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5\x01\x00\x04\x00")
	field := func(id byte, data []byte) {
		hdr.WriteByte(id)
		_ = binary.Write(&hdr, binary.LittleEndian, uint32(len(data)))
		hdr.Write(data)
	}
	field(2, []byte{0x31, 0xc1, 0xf2, 0xe6, 0xbf, 0x71, 0x43, 0x50, 0xbe, 0x58, 0x05, 0x21, 0x6a, 0xfc, 0x5a, 0xff})
	field(3, []byte{1, 0, 0, 0})
	field(4, make([]byte, 32))
	field(7, make([]byte, 16))
	field(11, []byte{1, 2, 3, 4})
	field(0, []byte("\r\n\r\n"))
	sum := sha256.Sum256(hdr.Bytes())
	var out bytes.Buffer
	out.Write(hdr.Bytes())
	out.Write(sum[:])
	out.Write(make([]byte, 32))
	out.Write(make([]byte, 16))
	return out.Bytes()
}

func TestDiagnosticRegressions(t *testing.T) {
	cases := []struct {
		name  string
		db    string
		entry string
		line  string
		want  contract.Code
	}{
		{
			name:  "filename-invalid-credentials-missing-entry",
			db:    "Invalid credentials were provided",
			entry: "Missing",
			line:  "Could not find entry with path Missing.",
			want:  "KEEPASSXC_NOT_FOUND",
		},
		{
			name:  "entry-invalid-credentials",
			db:    "base.kdbx",
			entry: "Invalid credentials were provided",
			line:  "Could not find entry with path Invalid credentials were provided.",
			want:  "KEEPASSXC_NOT_FOUND",
		},
		{
			name:  "entry-already-exists",
			db:    "base.kdbx",
			entry: "already exists",
			line:  "Could not find entry with path already exists.",
			want:  "KEEPASSXC_NOT_FOUND",
		},
		{
			name:  "filename-could-not-find-wrong-password",
			db:    "Could not find entry with path",
			entry: "Test",
			line:  "Error while reading the database: Invalid credentials were provided, please try again.",
			want:  "KEEPASSXC_UNLOCK_FAILED",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, r := fixture(t)
			dir := filepath.Dir(c.Args[0])
			db := writeValidDB(t, filepath.Join(dir, tc.db))
			c.Path = "keepassxc show"
			c.Args = []string{db, tc.entry, "Title"}
			fake(t, "printf 'Enter password to unlock %s: \\n%s\\n' \"$5\" '"+tc.line+"' >&2; exit 1")
			want := contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}
			if got := r.Decide(handle(t.Context(), c)); got != want {
				t.Fatalf("got %+v want %+v", got, want)
			}
		})
	}
}

func TestFramingPreparationAgreement(t *testing.T) {
	base3 := validKDBX3()
	mutated13 := bytes.Clone(base3)
	mutated13[13] = 17

	badSHA4 := validKDBX4()
	badSHA4[len(badSHA4)-16-32-1] ^= 0xff

	cases := map[string][]byte{
		"kdbx3-truncated-20":     base3[:20],
		"kdbx3-offset-13-17":     mutated13,
		"kdbx3-aes-unaligned":    base3[:len(base3)-1],
		"non-kdbx-bytes":         []byte("plain text file"),
		"kdbx4-corrupted-sha256": badSHA4,
		"kdbx4-truncated-header": validKDBX4()[:24],
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			c, r := fixture(t)
			dir := filepath.Dir(c.Args[0])
			db := filepath.Join(dir, "cut")
			if err := os.WriteFile(db, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "out")
			c.Path = "keepassxc add"
			c.Args = []string{db, "Fresh", out}
			fake(t, "exit 99")
			want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
			providertest.Refuses(t, Provider, c, want, dir)
			c.Flags["dry-run"] = "true"
			if got := r.Decide(handle(t.Context(), c)); got != want {
				t.Fatalf("dry-run: got %+v want %+v", got, want)
			}
			delete(c.Flags, "dry-run")
			if got := r.Decide(handle(t.Context(), c)); got != want {
				t.Fatalf("execute: got %+v want %+v", got, want)
			}
		})
	}
}
