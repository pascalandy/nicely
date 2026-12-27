package client

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestRestartFragment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staged")
	page := bytes.Repeat([]byte{37}, 512)
	if err := os.WriteFile(path, page, 0o600); err != nil {
		t.Fatal(err)
	}
	be := binary.BigEndian
	active := []byte{0, 0, 0, 9, 1, 2, 3, 4}
	old := []byte{0, 0, 0, 8, 5, 6, 7, 8}
	frame := make([]byte, 24+len(page))
	be.PutUint32(frame, 1)
	copy(frame[8:], old)
	copy(frame[24:], page)
	sum := walSum{12, 34}
	be.PutUint32(frame[16:], sum.a)
	be.PutUint32(frame[20:], sum.b)
	last := bytes.Clone(frame[:93])
	sum.add(be, last[:8])
	sum.add(be, page)
	be.PutUint32(last[16:], sum.a)
	be.PutUint32(last[20:], sum.b)
	check := func(name string, first, fragment []byte, want bool) {
		t.Helper()
		if validTail(path, bytes.NewReader(fragment), bytes.Clone(first), active, be) != want {
			t.Errorf("%s: want valid=%t", name, want)
		}
	}
	check("checkpoint", frame, last, true)
	check("short header", frame, last[:15], false)
	check("header alone", frame, last[:24], false)
	check("garbage", frame, bytes.Repeat([]byte{1}, 80), false)
	for _, offset := range []int{3, 7, 12, 17, 24, len(last) - 1} {
		bad := bytes.Clone(last)
		bad[offset] ^= 1
		check("altered fragment", frame, bad, false)
	}
	copy(last[8:], active)
	check("current salt", frame, last, false)
	clear(frame[8:24])
	clear(last[8:24])
	check("deferred truncation", frame, append(bytes.Clone(frame), last...), false)
}
