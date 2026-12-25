package oxipng

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const magic = "\x89PNG\r\n\x1a\n"

// TestMain lets the test binary stand in for oxipng, so no offline test needs the real program.
func TestMain(m *testing.M) {
	if mode := os.Getenv("OXIPNG_FAKE"); mode != "" {
		os.Exit(fake(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// tool puts the fake alone on PATH, and gives the path of its log of arguments.
func tool(t *testing.T, mode string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	script := fmt.Sprintf("#!/bin/sh\nOXIPNG_FAKE=%s exec '%s' \"$@\"\n", mode, self)
	if err := os.WriteFile(filepath.Join(bin, "oxipng"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("OXIPNG_LOG", log)
	t.Setenv("RUST_LOG", "trace")
	return log
}

// fake answers as oxipng 10.2.1 does. Each mode but "work" breaks one promise.
func fake(mode string, args []string) int {
	if slices.Contains(args, "--version") {
		fmt.Println("oxipng 10.2.1")
		return 0
	}
	if os.Getenv("RUST_LOG") != "" {
		return 9
	}
	if mode == "wait" {
		_ = os.WriteFile(os.Getenv("OXIPNG_LOG"), nil, 0o600)
		time.Sleep(time.Minute)
	}
	_ = os.WriteFile(os.Getenv("OXIPNG_LOG"), []byte(strings.Join(args, " ")), 0o600)
	if path := os.Getenv("OXIPNG_TOUCH"); path != "" {
		_ = os.WriteFile(path, []byte("another program"), 0o600)
	}
	var out, dir string
	var results []map[string]any
	dry := slices.Contains(args, "--dry-run")
	for i, arg := range args {
		switch {
		case arg == "--out":
			out = args[i+1]
		case arg == "--dir":
			dir = args[i+1]
		case strings.HasSuffix(arg, ".png") && args[i-1] != "--out":
			target := arg
			if out != "" {
				target = out
			} else if dir != "" {
				target = filepath.Join(dir, filepath.Base(arg))
			}
			before, _ := os.ReadFile(arg)
			after := repack(before)
			switch mode {
			case "truncated":
				after = after[:len(after)-20]
			case "trailing":
				after = append(after, "more"...)
			case "end":
				after = append(after[:len(after)-12], piece("IEND", []byte("x"))...)
			case "pixels":
				after = still(200, piece("tEXt", []byte("Comment\x00hello")))
			case "chunks":
				after = still(100)
			}
			if !dry {
				_ = os.WriteFile(target, after, 0o600)
			}
			row := map[string]any{"input": arg, "status": "success", "output": target, "insize": len(before), "outsize": len(after)}
			if text, ok := strings.CutPrefix(mode, "error-"); ok {
				row = map[string]any{"input": arg, "status": "error", "error": texts[text]}
			}
			results = append(results, row)
		}
	}
	switch mode {
	case "garbage":
		fmt.Println("Files processed: 1/1")
		return 0
	case "missing":
		results = results[1:]
	case "exit":
		defer os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"results": results})
	return 0
}

var texts = map[string]string{
	"invalid": "Invalid header detected; Not a PNG file", "cut": "Missing data in the file; the file is truncated",
	"data": "Invalid data found; unable to read PNG file", "crc": "CRC mismatch in gAMA chunk; May be recoverable by using --fix",
	"large": "Inflated data would exceed the maximum size (784 bytes)", "new": "a new error",
	"fragile": "The image contains a caBX chunk that would be invalidated by any file changes",
}

// repack compresses the pixels again, and keeps every other chunk.
func repack(data []byte) []byte {
	if bytes.Contains(data, []byte("acTL")) {
		return data
	}
	var out, pixels []byte
	rest := data[len(magic):]
	for len(rest) >= 12 {
		size := binary.BigEndian.Uint32(rest)
		name, body := string(rest[4:8]), rest[8:8+size]
		switch name {
		case "IDAT":
			pixels = append(pixels, body...)
		case "IEND":
			r, err := zlib.NewReader(bytes.NewReader(pixels))
			if err != nil {
				return data
			}
			raw, _ := io.ReadAll(r)
			out = append(out, piece("IDAT", pack(raw, zlib.BestCompression))...)
			out = append(out, piece("IEND", nil)...)
			if len(magic)+len(out) >= len(data) {
				return data
			}
			return append([]byte(magic), out...)
		default:
			out = append(out, piece(name, body)...)
		}
		rest = rest[12+size:]
	}
	return data
}

func pack(raw []byte, level int) []byte {
	var b bytes.Buffer
	w, _ := zlib.NewWriterLevel(&b, level)
	_, _ = w.Write(raw)
	_ = w.Close()
	return b.Bytes()
}

func piece(name string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	out = append(append(out, name...), data...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

// still makes an 8 by 8 RGB image without compression. extra goes before the pixels.
func still(shade byte, extra ...[]byte) []byte {
	raw := make([]byte, 0, 200)
	for range 8 {
		raw = append(append(raw, 0), bytes.Repeat([]byte{shade, 20, 30}, 8)...)
	}
	header := []byte{0, 0, 0, 8, 0, 0, 0, 8, 8, 2, 0, 0, 0}
	parts := append(append([][]byte{[]byte(magic), piece("IHDR", header)}, extra...), piece("IDAT", pack(raw, 0)), piece("IEND", nil))
	return bytes.Join(parts, nil)
}

// tagged is the usual input: shade 100 and one text chunk.
func tagged() []byte { return still(100, piece("tEXt", []byte("Comment\x00hello"))) }

// animated has two frames of the size of the image.
func animated() []byte {
	control := func(sequence byte) []byte {
		return piece("fcTL", []byte{0, 0, 0, sequence, 0, 0, 0, 8, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 10, 0, 0})
	}
	one := still(100, piece("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0}), control(0))
	raw := bytes.Repeat(append([]byte{0}, bytes.Repeat([]byte{9, 9, 9}, 8)...), 8)
	end := len(one) - 12
	return slices.Concat(one[:end], control(1), piece("fdAT", append([]byte{0, 0, 0, 2}, pack(raw, 0)...)), one[end:])
}

func shade(t *testing.T, path string) uint32 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(3, 3).RGBA()
	return r >> 8
}
