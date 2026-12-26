package client

import (
	"archive/zip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The messages come from the runs in sources.
func TestFailureTable(t *testing.T) {
	for message, code := range map[string]contract.Code{
		"   skipping: s.txt                   unable to get password": CodeEncrypted,
		"\n\nBreak signaled":                                                          CodeEncrypted,
		"gzip: stdin: unexpected end of file":                                         CodeInvalidArchive,
		"gzip: stdin: not in gzip format":                                             CodeInvalidArchive,
		"bzip2: Compressed file ends unexpectedly;":                                   CodeInvalidArchive,
		"xz: a.tar.xz: Unexpected end of input":                                       CodeInvalidArchive,
		"lzma: (stdin): Unexpected end of input":                                      CodeInvalidArchive,
		"lzop: unexpected end of file: a.lzo":                                         CodeInvalidArchive,
		"tar: Unexpected EOF in archive":                                              CodeInvalidArchive,
		"cpio: premature end of archive":                                              CodeInvalidArchive,
		"ar: /tmp/j.a: file format not recognized":                                    CodeInvalidArchive,
		"ar: /tmp/half.a is not a valid archive":                                      CodeInvalidArchive,
		"x/n.txt     bad CRC 172a61ab  (should be 2ee1)":                              CodeInvalidArchive,
		"[j.zip]\n  End-of-central-directory signature not found.  Either":            CodeInvalidArchive,
		"warning [empty.zip]:  zipfile is empty":                                      CodeInvalidArchive,
		"Open ERROR: Cannot open the file as [7z] archive":                            CodeInvalidArchive,
		"ERROR: Data Error : n.txt":                                                   CodeInvalidArchive,
		"\nUnexpected end of archiveatool: unrar ...: non-zero":                       CodeInvalidArchive,
		"gzip: bad.gz: invalid compressed data--format violated":                      CodeInvalidArchive,
		"gzip: stdin: invalid compressed data--crc error":                             CodeInvalidArchive,
		"gzip: stdin: decompression OK, trailing garbage ignored":                     CodeInvalidArchive,
		"bzip2: Data integrity error when decompressing.":                             CodeInvalidArchive,
		"bzip2: (stdin): trailing garbage after EOF ignored":                          CodeInvalidArchive,
		"lzop: bad.lzo: Compressed data violation":                                    CodeInvalidArchive,
		"lzop: bad.lzo: Checksum error":                                               CodeInvalidArchive,
		"lzop: bad.lzo: lzop file corrupted":                                          CodeInvalidArchive,
		"lzop: bad.lzo: block size too small -- recompile lzop":                       CodeInvalidArchive,
		"lzop: bad.lzo: warning: ignoring trailing garbage in lzop file":              CodeInvalidArchive,
		"xz: bad.xz: Compressed data is corrupt":                                      CodeInvalidArchive,
		"xz: bad.xz: File format not recognized":                                      CodeInvalidArchive,
		"gzip: bad.gz: header checksum 0x12cb != computed checksum 0x9bda":            CodeInvalidArchive,
		"gzip: bad.Z: corrupt input.":                                                 CodeInvalidArchive,
		"gzip: bad.Z: compressed with 28 bits, can only handle 16 bits":               CodeInvalidArchive,
		"gzip: bad.Z: warning, unknown flags 0x60":                                    CodeInvalidArchive,
		"bzip2: bad.bz2 is not a bzip2 file.":                                         CodeInvalidArchive,
		"bzip2: (stdin) is not a bzip2 file.":                                         CodeInvalidArchive,
		"lzop: bad.lzo: header corrupted (checksum error)":                            CodeInvalidArchive,
		"lzop: bad.lzo: not a lzop file":                                              CodeInvalidArchive,
		"lzop: bad.lzo: you need a newer version of lzop":                             CodeInvalidArchive,
		"tar: Skipping to next header":                                                CodeInvalidArchive,
		"tar: A lone zero block at 30":                                                CodeInvalidArchive,
		"cpio: malformed header: file name is not nul-terminated":                     CodeInvalidArchive,
		"cpio: warning: skipped 1 byte of junk":                                       CodeInvalidArchive,
		"cpio: warning: skipped 13822 bytes of junk":                                  CodeInvalidArchive,
		"error [bad.zip]:  missing 100 bytes in zipfile":                              CodeInvalidArchive,
		"warning [bad.zip]:  512 extra bytes at beginning or within zipfile":          CodeInvalidArchive,
		"file #1:  bad zipfile offset (local header sig):  512":                       CodeInvalidArchive,
		"error: invalid zip file with overlapped components (possible zip bomb)":      CodeInvalidArchive,
		"error: not enough memory for bomb detection":                                 CodeInvalidArchive,
		"ERROR: CRC Failed : a":                                                       CodeInvalidArchive,
		"Corrupt header is foundatool: unrar ...: non-zero return-code":               CodeInvalidArchive,
		"note.txt - the file header is corruptatool: unrar ...: non-zero return-code": CodeInvalidArchive,
		"note.txt             - checksum error":                                       CodeInvalidArchive,
		"note.txt             - checksum erroratool: unrar ...: non-zero return-code": CodeInvalidArchive,
		"Unknown method in txtatool: unrar ...: non-zero return-code":                 CodeInvalidArchive,
		"gzip: corrupt.gz: Permission denied":                                         contract.Runtime,
		"Something new":                                                               contract.Runtime,
		"":                                                                            contract.Runtime,
		"tar: x: No space left on device\ntar: Unexpected EOF in archive":             contract.Runtime,
		"lzop: cannot execute - No such file or directory":                            contract.Runtime,
	} {
		refusal, ok := errors.AsType[*CodeError](mapStderr("a", unexpected(message)))
		if !ok || refusal.Code != code {
			t.Errorf("%q: %v, want %s", message, refusal, code)
		}
	}
	for _, line := range []string{
		"1 block", "a.zip: extracted to `out' (multiple files in root)", "tar: Removing leading `/' from member names",
		"tar: Ignoring unknown extended header keyword 'LIBARCHIVE.creationtime'", "tar: old.txt: implausibly old time stamp 1960-01-01 00:00:00", "tar: new.txt: time stamp 2040-01-01 00:00:00 is 4.5 s in the future", "",
	} {
		if got := unexpected(line); got != "" {
			t.Errorf("%q is no failure", got)
		}
	}
}

// unzip lists a link as a file, so its kind comes from the directory of the zip.
func TestZipLinks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, m := range []struct {
		name string
		mode fs.FileMode
	}{{"d/f", 0o644}, {"out", fs.ModeSymlink | 0o777}, {"out/x", 0o644}} {
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate}
		h.SetMode(m.mode)
		content, err := w.CreateHeader(h)
		if err == nil {
			_, err = content.Write([]byte("/etc"))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	entries, ok := parse("zip", "        4  2026-12-25 22:38   d/f\n        4  2026-12-25 22:38   out\n        4  2026-12-25 22:38   out/x")
	if err := zipLinks(path, entries); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if entries[0].Kind != KindFile || entries[1].Kind != KindLink || entries[1].Target != "/etc" {
		t.Errorf("got %+v", entries)
	}
	refusal, _ := errors.AsType[*CodeError](archive{f: format{shape: "zip"}}.safe(entries))
	if refusal == nil || refusal.Code != CodeUnsafeArchive || refusal.Detail != "out/x" {
		t.Errorf("got %v", refusal)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// unzip makes a link for a zip of Atari, and a file for a zip of DOS.
	for system, kind := range map[byte]string{5: KindLink, 0: KindFile} {
		for at := 0; at < len(data)-6; at++ {
			if string(data[at:at+4]) == "PK\x01\x02" {
				data[at+5] = system
			}
		}
		entries[1].Kind = KindFile
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := zipLinks(path, entries); err != nil || entries[1].Kind != kind {
			t.Errorf("system %d: %v %v", system, entries[1].Kind, err)
		}
	}
	if zipLinks(path, entries[:2]) == nil {
		t.Error("a listing that differs from the directory passes")
	}
}
