package mat2

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func cssArchive(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("a{}")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func grayPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInputLimits(t *testing.T) {
	css := []byte("a{}")
	flat := cssArchive(t, "a.css")
	badSize := bytes.Clone(flat)
	// The uncompressed size starts 24 bytes into the central directory header.
	directory := binary.LittleEndian.Uint32(flat[len(flat)-6:])
	binary.LittleEndian.PutUint32(badSize[directory+24:], 4)
	badChunk := grayPNG(t, 1, 1)
	binary.BigEndian.PutUint32(badChunk[8:], 14) // IHDR has 13 bytes.
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 257)
	for i := range names {
		names[i] = fmt.Sprintf("a%d.css", i)
	}
	const limit = 16 << 20
	padded := bytes.Repeat([]byte(" "), limit+1)
	copy(padded, "/*")
	copy(padded[limit-5:], "*/a{}")
	for _, tc := range []struct {
		name, job, ext, policy string
		data                   []byte
		accept                 bool
	}{
		{"invalid UTF-8", "clean", ".css", "", []byte("/*\xff*/a{}"), false},
		{"NUL", "clean", ".css", "", []byte("/*\x00*/a{}"), false},
		{"nested", "clean", ".zip", "keep", cssArchive(t, "sub/a.css"), false},
		{"text member", "clean", ".zip", "keep", cssArchive(t, "a.txt"), false},
		{"non ASCII", "clean", ".zip", "keep", cssArchive(t, "é.css"), false},
		{"special", "clean", ".zip", "keep", cssArchive(t, "a+.css"), false},
		{"256 entries", "clean", ".zip", "", cssArchive(t, names[:256]...), true},
		{"257 entries", "clean", ".zip", "", cssArchive(t, names...), false},
		{"16 MiB", "clean", ".css", "", padded[:limit], true},
		{"16 MiB plus one", "clean", ".css", "", padded, false},
		{"pixel limit", "clean", ".png", "", grayPNG(t, 2048, 2048), true},
		{"extra row", "clean", ".png", "", grayPNG(t, 2048, 2049), false},
		{"light CSS", "lightweight", ".css", "", css, false},
		{"light ZIP", "lightweight", ".zip", "", flat, false},
		{"invalid policy", "clean", ".zip", "other", flat, false},
		{"misplaced policy", "clean", ".css", "keep", css, false},
		{"text", "clean", ".txt", "", css, false},
		{"JPEG", "clean", ".jpg", "", jpg.Bytes(), false},
		{"chunk length", "clean", ".png", "", badChunk, false},
		{"central size", "clean", ".zip", "", badSize, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, "exit 1")
			c.Path = "mat2 " + tc.job
			c.Args = []string{"source" + tc.ext, "out" + tc.ext}
			c.Flags = map[string]string{}
			if tc.policy != "" {
				c.Flags["unknown-members"] = tc.policy
			}
			if err := os.WriteFile(c.Args[0], tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if !tc.accept {
				providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, ".")
				return
			}
			c.Flags["dry-run"] = "true"
			if o := handle(t.Context(), c); len(o.Errors) != 0 {
				t.Fatal(o)
			}
		})
	}
}

func TestBinaryMembers(t *testing.T) {
	for _, ext := range []string{".bin", ".dat"} {
		for _, policy := range []string{"abort", "keep", "omit"} {
			t.Run(ext+"/"+policy, func(t *testing.T) {
				c := fixture(t, `[ "$1" = --inplace ] && [ "$2" = --unknown-members ] || exit 1
case "$3" in
keep) exit 0 ;;
omit) /bin/cp omitted.zip "$4" ;;
*) exit 1 ;;
esac`)
				c.Args = []string{"mixed.zip", "out.zip"}
				c.Flags = map[string]string{"unknown-members": policy}
				mixed := cssArchive(t, "a.css", "b"+ext)
				omitted := cssArchive(t, "a.css")
				for path, data := range map[string][]byte{"mixed.zip": mixed, "omitted.zip": omitted} {
					if err := os.WriteFile(path, data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if policy == "abort" {
					providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, ".")
					return
				}
				for _, dry := range []string{"true", "false"} {
					c.Flags["dry-run"] = dry
					if o := handle(t.Context(), c); len(o.Errors) != 0 {
						t.Fatal(o)
					}
				}
				want := mixed
				if policy == "omit" {
					want = omitted
				}
				if got, err := os.ReadFile("out.zip"); err != nil || !bytes.Equal(got, want) {
					t.Fatalf("unexpected %s output: %v", policy, err)
				}
			})
		}
	}
}
