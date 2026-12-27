package client

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestCompleteBatch(t *testing.T) {
	wav, err := hex.DecodeString("524946462600000057415645666d74201000000001000100803e0000007d00000200100064617461020000000100")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{wav[:43], wav[:45], append(bytes.Clone(wav), 0)} {
		if verify(bytes.NewReader(bad)) == nil {
			t.Fatal("accepted malformed WAV")
		}
	}
	dir := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("9.wav", wav)
	if number(dir, 2) == nil {
		t.Fatal("accepted missing clip")
	}
	second := bytes.Clone(wav)
	second[44] = 2
	write("10.wav", second)
	if err := number(dir, 2); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "line-000002.wav"))
	if err != nil || !bytes.Equal(b, second) {
		t.Fatal("clips out of order")
	}
	if publish(dir, t.TempDir()) == nil {
		t.Fatal("replaced existing directory")
	}
}
