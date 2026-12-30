package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

type kdbxField struct {
	id   byte
	data []byte
}

func kdbx3Fields(cipher [16]byte, ivLen int) []kdbxField {
	return []kdbxField{
		{2, cipher[:]},
		{3, []byte{1, 0, 0, 0}},
		{4, make([]byte, 32)},
		{5, make([]byte, 32)},
		{6, []byte{1, 0, 0, 0, 0, 0, 0, 0}},
		{7, make([]byte, ivLen)},
		{8, make([]byte, 32)},
		{9, make([]byte, 32)},
		{10, []byte{2, 0, 0, 0}},
		{0, []byte("\r\n\r\n")},
	}
}

func buildKDBX3Fields(fields []kdbxField, payloadLen int) []byte {
	var b bytes.Buffer
	b.WriteString(kdbxSignature)
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(3))
	for _, f := range fields {
		b.WriteByte(f.id)
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(f.data)))
		b.Write(f.data)
	}
	b.Write(make([]byte, payloadLen))
	return b.Bytes()
}

func buildKDBX3(cipher [16]byte, ivLen, payloadLen int) []byte {
	return buildKDBX3Fields(kdbx3Fields(cipher, ivLen), payloadLen)
}

func kdbx4Fields(cipher [16]byte, ivLen int) []kdbxField {
	return []kdbxField{
		{2, cipher[:]},
		{3, []byte{1, 0, 0, 0}},
		{4, make([]byte, 32)},
		{7, make([]byte, ivLen)},
		{11, []byte{1, 2, 3, 4}},
		{0, []byte("\r\n\r\n")},
	}
}

func buildKDBX4Fields(fields []kdbxField, payloadLen int) []byte {
	var hdr bytes.Buffer
	hdr.WriteString(kdbxSignature)
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(1))
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(4))
	for _, f := range fields {
		hdr.WriteByte(f.id)
		_ = binary.Write(&hdr, binary.LittleEndian, uint32(len(f.data)))
		hdr.Write(f.data)
	}
	sum := sha256.Sum256(hdr.Bytes())
	var out bytes.Buffer
	out.Write(hdr.Bytes())
	out.Write(sum[:])
	out.Write(make([]byte, 32))
	out.Write(make([]byte, payloadLen))
	return out.Bytes()
}

func buildKDBX4(cipher [16]byte, ivLen, payloadLen int) []byte {
	return buildKDBX4Fields(kdbx4Fields(cipher, ivLen), payloadLen)
}

func dropField(fields []kdbxField, id byte) []kdbxField {
	out := make([]kdbxField, 0, len(fields)-1)
	for _, f := range fields {
		if f.id != id {
			out = append(out, f)
		}
	}
	return out
}

func dupField(fields []kdbxField, id byte) []kdbxField {
	out := make([]kdbxField, 0, len(fields)+1)
	for _, f := range fields {
		out = append(out, f)
		if f.id == id {
			out = append(out, f)
		}
	}
	return out
}

func replaceField(fields []kdbxField, id byte, data []byte) []kdbxField {
	out := make([]kdbxField, len(fields))
	for i, f := range fields {
		if f.id == id {
			f.data = data
		}
		out[i] = f
	}
	return out
}

func insertBeforeEnd(fields []kdbxField, extra kdbxField) []kdbxField {
	out := make([]kdbxField, 0, len(fields)+1)
	out = append(out, fields[:len(fields)-1]...)
	out = append(out, extra, fields[len(fields)-1])
	return out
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
	mutated13 := bytes.Clone(baseBytes)
	mutated13[13] = 17
	if !invalidDatabase(writeBytes(t, mutated13)) {
		t.Fatal("accepted base.kdbx with offset 13 changed from 16 to 17")
	}
	for name, cut := range map[string][2]int{
		"drop-transform-seed":      {73, 108},
		"drop-transform-rounds":    {108, 119},
		"drop-encryption-iv":       {119, 138},
		"drop-protected-stream":    {138, 173},
		"drop-stream-start-bytes":  {173, 208},
		"drop-inner-random-stream": {208, 215},
	} {
		mut := append(bytes.Clone(baseBytes[:cut[0]]), baseBytes[cut[1]:]...)
		if !invalidDatabase(writeBytes(t, mut)) {
			t.Fatalf("accepted base.kdbx mutation %s", name)
		}
	}
	mutated216 := bytes.Clone(baseBytes)
	mutated216[216] = 20
	if !invalidDatabase(writeBytes(t, mutated216)) {
		t.Fatal("accepted base.kdbx with offset 216 changed from 4 to 20")
	}
}

func TestFramingValidationMatrix(t *testing.T) {
	validCases := map[string][]byte{
		"kdbx3-aes":           buildKDBX3(cipherAES, 16, 32),
		"kdbx3-twofish":       buildKDBX3(cipherTwofish, 16, 16),
		"kdbx3-chacha20":      buildKDBX3(cipherChaCha20, 12, 13),
		"kdbx3-stream-chacha": buildKDBX3Fields(replaceField(kdbx3Fields(cipherAES, 16), 10, []byte{3, 0, 0, 0}), 16),
		"kdbx3-comment":       buildKDBX3Fields(insertBeforeEnd(kdbx3Fields(cipherAES, 16), kdbxField{1, []byte("note")}), 16),
		"kdbx4-aes":           buildKDBX4(cipherAES, 16, 1),
		"kdbx4-chacha20":      buildKDBX4(cipherChaCha20, 12, 5),
		"kdbx4-public-custom": buildKDBX4Fields(insertBeforeEnd(kdbx4Fields(cipherAES, 16), kdbxField{12, []byte{1, 0}}), 16),
		"kdbx4-comment":       buildKDBX4Fields(insertBeforeEnd(kdbx4Fields(cipherAES, 16), kdbxField{1, []byte("note")}), 16),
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
	badComp[34] = 2

	f3 := kdbx3Fields(cipherAES, 16)
	f4 := kdbx4Fields(cipherAES, 16)

	invalidCases := map[string][]byte{
		"empty":                  nil,
		"non-kdbx":               []byte("not a keepass database at all"),
		"truncated-20":           buildKDBX3(cipherAES, 16, 16)[:20],
		"bad-major":              badMajor,
		"unknown-cipher":         buildKDBX3([16]byte{1, 2, 3}, 16, 16),
		"bad-compression":        badComp,
		"bad-chacha-iv":          buildKDBX3(cipherChaCha20, 16, 16),
		"kdbx3-aes-unaligned":    buildKDBX3(cipherAES, 16, 15),
		"kdbx3-twofish-unalign":  buildKDBX3(cipherTwofish, 16, 17),
		"kdbx3-empty-payload":    buildKDBX3(cipherAES, 16, 0),
		"kdbx3-rounds-zero":      buildKDBX3Fields(replaceField(f3, 6, make([]byte, 8)), 16),
		"kdbx3-stream-0":         buildKDBX3Fields(replaceField(f3, 10, []byte{0, 0, 0, 0}), 16),
		"kdbx3-stream-1":         buildKDBX3Fields(replaceField(f3, 10, []byte{1, 0, 0, 0}), 16),
		"kdbx3-stream-4":         buildKDBX3Fields(replaceField(f3, 10, []byte{4, 0, 0, 0}), 16),
		"kdbx3-eoh-len-0":        buildKDBX3Fields(replaceField(f3, 0, nil), 16),
		"kdbx3-eoh-len-20":       buildKDBX3Fields(replaceField(f3, 0, make([]byte, 20)), 16),
		"kdbx3-eoh-wrong":        buildKDBX3Fields(replaceField(f3, 0, []byte("AAAA")), 16),
		"kdbx3-unknown-id":       buildKDBX3Fields(insertBeforeEnd(f3, kdbxField{99, []byte("x")}), 16),
		"kdbx3-kdbx4-kdf-id":     buildKDBX3Fields(insertBeforeEnd(f3, kdbxField{11, []byte("x")}), 16),
		"kdbx4-truncated-header": buildKDBX4(cipherAES, 16, 16)[:24],
		"kdbx4-bad-sha":          badKDBX4Hash,
		"kdbx4-mutated-header":   badKDBX4Header,
		"kdbx4-empty-payload":    buildKDBX4(cipherAES, 16, 0),
		"kdbx4-eoh-len-0":        buildKDBX4Fields(replaceField(f4, 0, nil), 16),
		"kdbx4-eoh-len-20":       buildKDBX4Fields(replaceField(f4, 0, make([]byte, 20)), 16),
		"kdbx4-eoh-wrong":        buildKDBX4Fields(replaceField(f4, 0, []byte("AAAA")), 16),
		"kdbx4-unknown-id":       buildKDBX4Fields(insertBeforeEnd(f4, kdbxField{99, []byte("x")}), 16),
	}
	for _, id := range []byte{2, 3, 4, 5, 6, 7, 8, 9, 10} {
		label := strconv.Itoa(int(id))
		invalidCases["kdbx3-missing-"+label] = buildKDBX3Fields(dropField(f3, id), 16)
		invalidCases["kdbx3-dup-"+label] = buildKDBX3Fields(dupField(f3, id), 16)
	}
	for _, id := range []byte{2, 3, 4, 7, 11} {
		label := strconv.Itoa(int(id))
		invalidCases["kdbx4-missing-"+label] = buildKDBX4Fields(dropField(f4, id), 16)
		invalidCases["kdbx4-dup-"+label] = buildKDBX4Fields(dupField(f4, id), 16)
	}
	for _, id := range []byte{5, 6, 8, 9, 10} {
		invalidCases["kdbx4-legacy-"+strconv.Itoa(int(id))] = buildKDBX4Fields(insertBeforeEnd(f4, kdbxField{id, make([]byte, 4)}), 16)
	}
	for name, raw := range invalidCases {
		if !invalidDatabase(writeBytes(t, raw)) {
			t.Fatalf("%s: accepted invalid database", name)
		}
	}
}
