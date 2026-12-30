package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func buildKDBX3(cipher [16]byte, ivLen, payloadLen int) []byte {
	var b bytes.Buffer
	b.WriteString(kdbxSignature)
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(3))
	field := func(id byte, data []byte) {
		b.WriteByte(id)
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(data)))
		b.Write(data)
	}
	field(2, cipher[:])
	field(3, []byte{1, 0, 0, 0})
	field(4, make([]byte, 32))
	field(5, make([]byte, 32))
	field(6, make([]byte, 8))
	field(7, make([]byte, ivLen))
	field(8, make([]byte, 32))
	field(9, make([]byte, 32))
	field(10, []byte{2, 0, 0, 0})
	field(0, []byte("\r\n\r\n"))
	b.Write(make([]byte, payloadLen))
	return b.Bytes()
}

func buildKDBX4(cipher [16]byte, ivLen, payloadLen int) []byte {
	var hdr bytes.Buffer
	hdr.WriteString(kdbxSignature)
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(1))
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(4))
	field := func(id byte, data []byte) {
		hdr.WriteByte(id)
		_ = binary.Write(&hdr, binary.LittleEndian, uint32(len(data)))
		hdr.Write(data)
	}
	field(2, cipher[:])
	field(3, []byte{1, 0, 0, 0})
	field(4, make([]byte, 32))
	field(7, make([]byte, ivLen))
	field(11, []byte{1, 2, 3, 4})
	field(0, []byte("\r\n\r\n"))
	sum := sha256.Sum256(hdr.Bytes())
	var out bytes.Buffer
	out.Write(hdr.Bytes())
	out.Write(sum[:])
	out.Write(make([]byte, 32))
	out.Write(make([]byte, payloadLen))
	return out.Bytes()
}

func writeBytes(t *testing.T, raw []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db.kdbx")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFramingLiveFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "live.json"))
	if err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Fixtures map[string]string
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	validFixtures := []string{
		"base.kdbx", "second.kdbx", "otp.kdbx", "binary.kdbx",
		"conflict.kdbx", "rich-more.kdbx", "rich-newer.kdbx",
		"loss.kdbx", "bytes-first", "bytes-second", "duplicate-db",
	}
	for _, name := range validFixtures {
		data, err := base64.StdEncoding.DecodeString(plan.Fixtures[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if invalidDatabase(writeBytes(t, data)) {
			t.Fatalf("rejected valid fixture %s", name)
		}
	}
	for _, name := range []string{"cut", "bin", "pass", "data.xml"} {
		data, err := base64.StdEncoding.DecodeString(plan.Fixtures[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !invalidDatabase(writeBytes(t, data)) {
			t.Fatalf("accepted invalid fixture %s", name)
		}
	}
	baseBytes, err := base64.StdEncoding.DecodeString(plan.Fixtures["base.kdbx"])
	if err != nil {
		t.Fatal(err)
	}
	if !invalidDatabase(writeBytes(t, baseBytes[:20])) {
		t.Fatal("accepted base.kdbx truncated to 20 bytes")
	}
	mutated := bytes.Clone(baseBytes)
	mutated[13] = 17
	if !invalidDatabase(writeBytes(t, mutated)) {
		t.Fatal("accepted base.kdbx with offset 13 changed from 16 to 17")
	}
}

func TestFramingValidationMatrix(t *testing.T) {
	validCases := map[string][]byte{
		"kdbx3-aes":      buildKDBX3(cipherAES, 16, 32),
		"kdbx3-twofish":  buildKDBX3(cipherTwofish, 16, 16),
		"kdbx3-chacha20": buildKDBX3(cipherChaCha20, 12, 13),
		"kdbx4-aes":      buildKDBX4(cipherAES, 16, 1),
		"kdbx4-chacha20": buildKDBX4(cipherChaCha20, 12, 5),
	}
	for name, raw := range validCases {
		if invalidDatabase(writeBytes(t, raw)) {
			t.Fatalf("%s: rejected valid database", name)
		}
	}

	badKDBX4Hash := buildKDBX4(cipherAES, 16, 16)
	badKDBX4Hash[len(badKDBX4Hash)-16-32-1] ^= 0xff

	badKDBX4Header := buildKDBX4(cipherAES, 16, 16)
	badKDBX4Header[15] ^= 0xff

	badMajor := buildKDBX3(cipherAES, 16, 16)
	badMajor[10] = 5

	badComp := buildKDBX3(cipherAES, 16, 16)
	// Compression field data sits right after preamble(12) + cipher(19) + comp header(3).
	badComp[34] = 2

	badCipher := buildKDBX3([16]byte{1, 2, 3}, 16, 16)

	badIV := buildKDBX3(cipherChaCha20, 16, 16)

	invalidCases := map[string][]byte{
		"empty":                  nil,
		"non-kdbx":               []byte("not a keepass database at all"),
		"truncated-20":           buildKDBX3(cipherAES, 16, 16)[:20],
		"bad-major":              badMajor,
		"unknown-cipher":         badCipher,
		"bad-compression":        badComp,
		"bad-chacha-iv":          badIV,
		"kdbx3-aes-unaligned":    buildKDBX3(cipherAES, 16, 15),
		"kdbx3-twofish-unalign":  buildKDBX3(cipherTwofish, 16, 17),
		"kdbx3-empty-payload":    buildKDBX3(cipherAES, 16, 0),
		"kdbx4-truncated-header": buildKDBX4(cipherAES, 16, 16)[:24],
		"kdbx4-bad-sha":          badKDBX4Hash,
		"kdbx4-mutated-header":   badKDBX4Header,
		"kdbx4-empty-payload":    buildKDBX4(cipherAES, 16, 0),
	}
	for name, raw := range invalidCases {
		if !invalidDatabase(writeBytes(t, raw)) {
			t.Fatalf("%s: accepted invalid database", name)
		}
	}
}
