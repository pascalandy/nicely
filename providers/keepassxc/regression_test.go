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

type rawField struct {
	id   byte
	data []byte
}

func kdbx3Raw(omit byte, eoh []byte) []byte {
	fields := []rawField{
		{2, []byte{0x31, 0xc1, 0xf2, 0xe6, 0xbf, 0x71, 0x43, 0x50, 0xbe, 0x58, 0x05, 0x21, 0x6a, 0xfc, 0x5a, 0xff}},
		{3, []byte{1, 0, 0, 0}},
		{4, make([]byte, 32)},
		{5, make([]byte, 32)},
		{6, []byte{1, 0, 0, 0, 0, 0, 0, 0}},
		{7, make([]byte, 16)},
		{8, make([]byte, 32)},
		{9, make([]byte, 32)},
		{10, []byte{2, 0, 0, 0}},
	}
	var b bytes.Buffer
	b.WriteString("\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5\x01\x00\x03\x00")
	write := func(id byte, data []byte) {
		b.WriteByte(id)
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(data)))
		b.Write(data)
	}
	for _, f := range fields {
		if f.id != omit {
			write(f.id, f.data)
		}
	}
	write(0, eoh)
	b.Write(make([]byte, 16))
	return b.Bytes()
}

func kdbx4Raw(omit byte, eoh []byte) []byte {
	fields := []rawField{
		{2, []byte{0x31, 0xc1, 0xf2, 0xe6, 0xbf, 0x71, 0x43, 0x50, 0xbe, 0x58, 0x05, 0x21, 0x6a, 0xfc, 0x5a, 0xff}},
		{3, []byte{1, 0, 0, 0}},
		{4, make([]byte, 32)},
		{7, make([]byte, 16)},
		{11, []byte{1, 2, 3, 4}},
	}
	var hdr bytes.Buffer
	hdr.WriteString("\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5\x01\x00\x04\x00")
	write := func(id byte, data []byte) {
		hdr.WriteByte(id)
		_ = binary.Write(&hdr, binary.LittleEndian, uint32(len(data)))
		hdr.Write(data)
	}
	for _, f := range fields {
		if f.id != omit {
			write(f.id, f.data)
		}
	}
	write(0, eoh)
	sum := sha256.Sum256(hdr.Bytes())
	var out bytes.Buffer
	out.Write(hdr.Bytes())
	out.Write(sum[:])
	out.Write(make([]byte, 32))
	out.Write(make([]byte, 16))
	return out.Bytes()
}

func validKDBX4() []byte {
	return kdbx4Raw(0, []byte("\r\n\r\n"))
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

	eoh := []byte("\r\n\r\n")
	mutatedEOHLen := bytes.Clone(base3)
	// EndOfHeader in validKDBX3 sits 23 bytes before the end (3-byte header + 4-byte EOH + 16-byte payload).
	mutatedEOHLen[len(mutatedEOHLen)-22] = 20

	cases := map[string][]byte{
		"kdbx3-truncated-20":             base3[:20],
		"kdbx3-offset-13-17":             mutated13,
		"kdbx3-aes-unaligned":            base3[:len(base3)-1],
		"kdbx3-missing-cipher":           kdbx3Raw(2, eoh),
		"kdbx3-missing-compression":      kdbx3Raw(3, eoh),
		"kdbx3-missing-master-seed":      kdbx3Raw(4, eoh),
		"kdbx3-missing-transform-seed":   kdbx3Raw(5, eoh),
		"kdbx3-missing-transform-rounds": kdbx3Raw(6, eoh),
		"kdbx3-missing-encryption-iv":    kdbx3Raw(7, eoh),
		"kdbx3-missing-protected-stream": kdbx3Raw(8, eoh),
		"kdbx3-missing-stream-start":     kdbx3Raw(9, eoh),
		"kdbx3-missing-inner-stream-id":  kdbx3Raw(10, eoh),
		"kdbx3-eoh-len-4-to-20":          mutatedEOHLen,
		"kdbx3-eoh-len-0":                kdbx3Raw(0, nil),
		"kdbx3-eoh-wrong-content":        kdbx3Raw(0, []byte("AAAA")),
		"non-kdbx-bytes":                 []byte("plain text file"),
		"kdbx4-corrupted-sha256":         badSHA4,
		"kdbx4-truncated-header":         validKDBX4()[:24],
		"kdbx4-missing-cipher":           kdbx4Raw(2, eoh),
		"kdbx4-missing-compression":      kdbx4Raw(3, eoh),
		"kdbx4-missing-master-seed":      kdbx4Raw(4, eoh),
		"kdbx4-missing-encryption-iv":    kdbx4Raw(7, eoh),
		"kdbx4-missing-kdf-parameters":   kdbx4Raw(11, eoh),
		"kdbx4-eoh-len-20":               kdbx4Raw(0, make([]byte, 20)),
		"kdbx4-eoh-len-0":                kdbx4Raw(0, nil),
		"kdbx4-eoh-wrong-content":        kdbx4Raw(0, []byte("AAAA")),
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
