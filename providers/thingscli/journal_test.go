package things

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Build committed page-one frames followed by a detached spill.
func journalFixture(page []byte, sizes, spill []uint32) ([]byte, []byte) {
	be, native := binary.BigEndian, binary.NativeEndian
	w := make([]byte, 32)
	be.PutUint32(w, 0x377f0682)
	be.PutUint32(w[4:], 3007000)
	be.PutUint32(w[8:], 512)
	copy(w[16:], "saltpair")
	var a, b uint32
	add := func(order binary.ByteOrder, data []byte) {
		for len(data) > 0 {
			a += order.Uint32(data) + b
			b += order.Uint32(data[4:]) + a
			data = data[8:]
		}
	}
	add(binary.LittleEndian, w[:24])
	be.PutUint32(w[24:], a)
	be.PutUint32(w[28:], b)
	for _, size := range sizes {
		f := make([]byte, 536)
		be.PutUint32(f, 1)
		be.PutUint32(f[4:], size)
		copy(f[8:], w[16:24])
		copy(f[24:], page)
		be.PutUint32(f[52:], size)
		add(binary.LittleEndian, f[:8])
		add(binary.LittleEndian, f[24:])
		be.PutUint32(f[16:], a)
		be.PutUint32(f[20:], b)
		w = append(w, f...)
	}
	h := make([]byte, 48)
	native.PutUint32(h, 3007000)
	h[12] = 1
	native.PutUint16(h[14:], 512)
	native.PutUint32(h[16:], uint32(len(sizes)))
	native.PutUint32(h[20:], sizes[len(sizes)-1])
	native.PutUint32(h[24:], a)
	native.PutUint32(h[28:], b)
	copy(h[32:], w[16:24])
	a, b = 0, 0
	add(native, h[:40])
	native.PutUint32(h[40:], a)
	native.PutUint32(h[44:], b)
	// The first spill frame followed a different, overwritten frame.
	a, b = 1, 2
	for _, n := range spill {
		f := make([]byte, 536)
		copy(f[8:], w[16:24])
		be.PutUint32(f, n)
		add(binary.LittleEndian, f[:8])
		add(binary.LittleEndian, f[24:])
		be.PutUint32(f[16:], a)
		be.PutUint32(f[20:], b)
		w = append(w, f...)
	}
	return w, append(h, h...)
}

func TestOpenJournal(t *testing.T) {
	for _, name := range []string{"spill", "existing", "deferred", "restart", "whole-frame-cut", "broken-deferred", "partial", "first-shrink", "regrow", "damaged", "commit", "cut", "missing-index", "salt", "bad-index", "stale", "checksum"} {
		t.Run(name, func(t *testing.T) {
			c, _ := fake(t, goodSQL, goodCLI)
			path := c.Args[0]
			page, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			w, h := journalFixture(page, []uint32{2, 1, 1}, []uint32{3, 4})
			if name == "existing" || name == "restart" || name == "deferred" || name == "broken-deferred" {
				w, h = journalFixture(page, []uint32{4}, []uint32{2, 3})
				if name == "deferred" || name == "broken-deferred" {
					for i := 32 + 536; i < len(w); i += 536 {
						clear(w[i+8 : i+24])
					}
					if name == "broken-deferred" {
						w[len(w)-536+8] = 1
					}
				}
				if name == "restart" {
					old := make([]byte, 536)
					binary.BigEndian.PutUint32(old, 2)
					binary.BigEndian.PutUint32(old[8:], binary.BigEndian.Uint32(w[16:])-1)
					w = append(w, old...)
				}
			}
			partial := name == "partial" || name == "first-shrink" || name == "regrow"
			if partial {
				write(t, path, append(page, page...))
				w = w[:len(w)-2*536]
				if name != "partial" {
					sizes := []uint32{1, 1}
					if name == "regrow" {
						sizes = []uint32{4, 1, 2, 2}
						binary.BigEndian.PutUint32(page[28:], 2)
						write(t, path, append(page, make([]byte, 3*512)...))
					}
					w, h = journalFixture(page, sizes, nil)
					h = binary.NativeEndian.AppendUint32(h, uint32(len(sizes)-1))
				}
				count := "1"
				if name == "regrow" {
					count = "2"
				}
				write(t, filepath.Join(os.Getenv("PATH"), "sqlite3"), []byte(`#!/bin/sh
if [ "$1" = --version ]; then echo 3.55.0; exit; fi
case "$6" in
 .backup*) /bin/dd if="$5" of="${5%/*}/copy.sqlite" bs=512 count=`+count+` 2>/dev/null;;
 SELECT*) echo 0;;
 *) printf 'ok\n5\n';;
esac
`))
			}
			switch name {
			case "whole-frame-cut":
				w = w[:32+2*536]
			case "bad-index":
				h[40] ^= 1
			case "stale":
				w = append(w, 0)
			case "checksum":
				w[len(w)-536+17] ^= 1
			case "damaged":
				w[32+536+100] ^= 1
			case "commit":
				w[len(w)-536+7] = 1
			case "cut":
				w = w[:len(w)-1]
			case "salt":
				w[32+2*536+8] ^= 1
			}
			write(t, path+"-wal", w)
			if name != "missing-index" {
				write(t, path+"-shm", h)
			}
			o := read(t.Context(), c)
			if name == "spill" || name == "existing" || name == "restart" || name == "deferred" || partial {
				if len(o.Errors) != 0 {
					t.Fatal(o.Errors)
				}
			} else if len(o.Errors) != 1 || o.Errors[0].Code != "THINGSCLI_WAL_INVALID" {
				t.Fatal(o.Errors)
			}
		})
	}
}
