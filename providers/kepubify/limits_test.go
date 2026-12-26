package kepubify

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/kepubify/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// claimed writes book.epub again. The ZIP index gives size as the unpacked length of the file called name.
func claimed(t *testing.T, to, name, data string, size uint64) {
	t.Helper()
	files, names := read(t, "testdata/book.epub")
	if _, known := files[name]; !known {
		names = append(names, name)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, each := range names {
		header, text := &zip.FileHeader{Name: each, Method: zip.Deflate}, files[each]
		if each == name {
			text = data
		}
		var packed bytes.Buffer
		w, err := flate.NewWriter(&packed, flate.BestSpeed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil || w.Close() != nil {
			t.Fatal(err)
		}
		header.CompressedSize64, header.UncompressedSize64 = uint64(packed.Len()), uint64(len(text)) //nolint:gosec // A length is never negative.
		if each == name {
			header.UncompressedSize64 = size
		}
		raw, err := z.CreateRaw(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raw.Write(packed.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, to, out.String())
}

// TestLimits checks each limit, also when the ZIP index gives a wrong size, and which hint the caller gets.
func TestLimits(t *testing.T) {
	tool(t, "")
	const chapter, large, zipped = 64 << 20, "kepubify.hint.book.large", "kepubify.hint.book.zip"
	long := string(make([]byte, 1<<20))
	for name, tc := range map[string]struct {
		file, data string
		size       uint64
		hint       string
	}{
		"unpacked book":      {"OEBPS/pic.png", "x", 2<<30 - 100, large},
		"huge file":          {"OEBPS/pic.png", "x", 1 << 40, large},
		"chapter":            {"OEBPS/one.xhtml", "x", chapter + 1, large},
		"package":            {"OEBPS/content.opf", "x", chapter + 1, large},
		"container":          {"META-INF/container.xml", "x", chapter + 1, large},
		"encryption":         {"META-INF/encryption.xml", "x", chapter + 1, ""},
		"lying package":      {"OEBPS/content.opf", long, 100, zipped},
		"lying chapter":      {"OEBPS/one.xhtml", long, 100, zipped},
		"lying picture":      {"OEBPS/pic.png", long, 100, zipped},
		"picture is shorter": {"OEBPS/pic.png", "x", 100, zipped},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "a.epub")
			claimed(t, input, tc.file, tc.data, tc.size)
			refusesBook(t, dir, input, tc.hint)
		})
	}
	t.Run("packed book", func(t *testing.T) {
		dir := t.TempDir()
		input := book(t, filepath.Join(dir, "a.epub"))
		// The end of the file is a hole, so it takes no space.
		if err := os.Truncate(input, 2<<30+1); err != nil {
			t.Fatal(err)
		}
		v, _ := run(t, newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub")))
		if v.Lead != client.CodeInputInvalid || v.Exit != contract.ExitUsage || names(t, dir) != "a.epub" {
			t.Errorf("%+v, left %q", v, names(t, dir))
		}
	})
	t.Run("name twice", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "a.epub")
		raw, err := os.ReadFile("testdata/book.epub")
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, input, string(bytes.ReplaceAll(raw, []byte("OEBPS/two.xhtml"), []byte("OEBPS/one.xhtml"))))
		refusesBook(t, dir, input, zipped)
	})
}

func refusesBook(t *testing.T, dir, input, hint string) {
	t.Helper()
	call := newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub"))
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}, dir)
	out := convert(t.Context(), call)
	if want := provider.Fail(call, client.CodeInputInvalid, "kepubify.error.book", hint, nil).Errors[0].Hint; hint != "" && out.Errors[0].Hint != want {
		t.Errorf("hint %q", out.Errors[0].Hint)
	}
}
