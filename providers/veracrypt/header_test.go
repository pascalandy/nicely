package veracrypt

import (
	"crypto/aes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"hash"
	"hash/crc32"
	"os"
	"testing"
)

// opens decrypts a header of an AES volume with a password, as VeraCrypt does before a mount. It mounts nothing.
func opens[H hash.Hash](t *testing.T, header []byte, password string, h func() H) bool {
	t.Helper()
	keys, err := pbkdf2.Key(h, password, header[:64], 500_000, 64)
	if err != nil {
		t.Fatal(err)
	}
	data, err := aes.NewCipher(keys[:32])
	if err != nil {
		t.Fatal(err)
	}
	second, err := aes.NewCipher(keys[32:])
	if err != nil {
		t.Fatal(err)
	}
	// This is the XTS mode for block number zero.
	var tweak [16]byte
	second.Encrypt(tweak[:], tweak[:])
	clear := make([]byte, 0, 448)
	for at := 64; at < 512; at += 16 {
		var block [16]byte
		for i := range block {
			block[i] = header[at+i] ^ tweak[i]
		}
		data.Decrypt(block[:], block[:])
		carry := byte(0)
		for i := range block {
			block[i] ^= tweak[i]
			tweak[i], carry = tweak[i]<<1|carry, tweak[i]>>7
		}
		tweak[0] ^= carry * 0x87
		clear = append(clear, block[:]...)
	}
	return string(clear[:4]) == "VERA" && binary.BigEndian.Uint32(clear[188:]) == crc32.ChecksumIEEE(clear[:188])
}

func TestRealPassword(t *testing.T) {
	useReal(t)
	const password = "été 日本, long enough"
	write(t, "pw", password+"\n")
	made := func(name string, more flags) (first, backup []byte) {
		done(t, "volume create", name, volumeFlags(more))
		volume, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return volume[:512], volume[len(volume)-131072:][:512]
	}
	first, backup := made("default.hc", nil)
	if !opens(t, first, password, sha512.New) || !opens(t, backup, password, sha512.New) || opens(t, first, password+" ", sha512.New) {
		t.Error("the password does not open the default volume, or another one does")
	}
	first, _ = made("sha256.hc", flags{"hash": "sha-256"})
	if !opens(t, first, password, sha256.New) || opens(t, first, password, sha512.New) {
		t.Error("--hash does not choose the hash of the header")
	}
	first, _ = made("serpent.hc", flags{"encryption": "serpent"})
	if opens(t, first, password, sha512.New) {
		t.Error("--encryption does not choose the cipher of the header")
	}
}
