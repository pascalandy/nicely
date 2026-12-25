package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestSplitName(t *testing.T) {
	for name, want := range map[string]string{
		"a.tar.gz": "a|tar.gz", "a.TGZ": "a|tar.gz", "a.txt.gz": "a.txt|gz", "a.tar.7z": "a|tar.7z", "a.Z": "a|z", "a.tar.Z": "a|tar.z", "a.war": "a|jar",
		"a.tbz": "a.tbz|", "a.tar.lz": "a.tar.lz|", "a.zst": "a.zst|", "gz": "gz|", ".tar": "|tar",
	} {
		if stem, f, _ := splitName(name); stem+"|"+f.name != want {
			t.Errorf("%s: %s|%s, want %s", name, stem, f.name, want)
		}
	}
}

// The lines come from sources/atool-experiments.txt.
func TestParse(t *testing.T) {
	for _, tc := range []struct{ shape, text, want string }{
		{"tar", "drwxr-xr-x me/me     0 2026-12-25 22:38 d/", "folder d/ 0 "},
		{"tar", "-rw-r--r-- me/me     1 2026-12-25 22:38 d/n\\nl\\303\\251\\\\", "file d/n\nlé\\ 1 "},
		{"tar", "lrwxrwxrwx me/me     0 2026-12-25 22:38 d/link -> a.txt", "link d/link 0 a.txt"},
		{"tar", "hrw-r--r-- me/me     0 2026-12-25 22:38 hard.txt link to s.txt", "hardlink hard.txt 0 s.txt"},
		{"tar", "prw-r--r-- a b/c d     0 2026-12-25 22:38 pipe", "special pipe 0 "},
		{"cpio", "-rw-r--r--   1 me   me          1 Dec 25 22:38 d/n\nl", "file d/n\nl 1 "},
		{"cpio", "lrwxrwxrwx   1 me   me          5 Dec 25  2020 d/link -> a.txt", "link d/link 0 a.txt"},
		{"ar", "rw-r--r-- 0/0      5 Jan  1 00:00 1970 solo.txt", "file solo.txt 5 "},
		{"zip", "        0  2026-12-25 22:38   d/", "folder d/ 0 "},
		{"zip", "        5  2026-12-25 22:38    lead b.txt", "file  lead b.txt 5 "},
		{"7z", "Path = d = e: f\nSize = 4\nAttributes = A -rw-r--r--\n", "file d = e: f 4 "},
		{"7z", "Path = d\nSize = 0\nAttributes = D drwxr-xr-x\n", "folder d 0 "},
		{"7z", "Path = d\nSize = 0\nAttributes = RD dr-xr-xr-x\n", "folder d 0 "},
		{"rar", "Details: RAR 5\n\n        Name: note.txt\n        Type: File\n        Size: 15\n Packed size: 9\n  Attributes: -rw-r--r--\n", "file note.txt 15 "},
		{"rar", "        Name: d\n        Type: Directory\n", "folder d 0 "},
	} {
		entries, ok := parse(tc.shape, tc.text)
		if !ok || len(entries) != 1 {
			t.Errorf("%s: %q gives %v %v", tc.shape, tc.text, entries, ok)
			continue
		}
		e := entries[0]
		if got := fmt.Sprintf("%s %s %d %s", e.Kind, e.Name, e.Size, e.Target); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.shape, got, tc.want)
		}
	}
	for _, shape := range []string{"tar", "cpio", "ar", "zip", "7z", "rar"} {
		if entries, ok := parse(shape, "Another shape"); ok {
			t.Errorf("%s: drift gives %v", shape, entries)
		}
	}
}

func TestCpioNeedsItsFolders(t *testing.T) {
	a := archive{f: format{shape: "cpio"}}
	if err := a.safe([]Entry{{Name: "d", Kind: KindFolder}, {Name: "./d/x", Kind: KindFile}}); err != nil {
		t.Error(err)
	}
	refusal, ok := errors.AsType[*CodeError](a.safe([]Entry{{Name: "d/x", Kind: KindFile}}))
	if !ok || refusal.Code != CodeUnsupported {
		t.Errorf("got %v", refusal)
	}
}

func TestMarks(t *testing.T) {
	head := func(size int) string { return fmt.Sprintf("%-48s%-10d`\n", "a.txt/", size) }
	for _, tc := range []struct {
		name, whole string
		cuts        []int
	}{
		{"tar", strings.Repeat("x", 512) + strings.Repeat("\x00", 1024), []int{0, 512, 1024, 1535}},
		{"a", "!<arch>\n" + head(3) + "abc\n" + head(2) + "de", []int{0, 7, 20, 69, 90, 133}},
		{"rar", "Rar!\x1a\x07\x01\x00", []int{0, 5}},
		{"gz", "x", []int{0}},
	} {
		path := filepath.Join(t.TempDir(), "f")
		check := func(content string) bool {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			whole, err := marks(path, tc.name)
			if err != nil {
				t.Fatal(err)
			}
			return whole
		}
		if !check(tc.whole) {
			t.Errorf("%s: the whole file is refused", tc.name)
		}
		for _, cut := range tc.cuts {
			if check(tc.whole[:cut]) {
				t.Errorf("%s: a cut at %d passes", tc.name, cut)
			}
		}
	}
}

// A name that another program takes after the check stops the publication, and every moved item goes back.
func TestPublishTakesItemsBack(t *testing.T) {
	dir := t.TempDir()
	var tr unpacked
	for _, name := range []string{"a", "b"} {
		path := dir + "/work-" + name
		if err := os.WriteFile(path, []byte("new"), 0o600); err != nil {
			t.Fatal(err)
		}
		tr.add(member{name: name, path: path, kind: KindFile, mode: 0o600})
	}
	if err := os.WriteFile(dir+"/b", []byte("LATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := publish([]unpacked{tr}, []string{dir + "/a", dir + "/b"}, dir, false)
	refusal, ok := errors.AsType[*CodeError](err)
	late, _ := os.ReadFile(dir + "/b")
	if _, gone := os.Lstat(dir + "/a"); !ok || refusal.Code != CodeOutputConflict || gone == nil || string(late) != "LATE" {
		t.Errorf("%v %v %q", err, gone, late)
	}
}

// The messages come from sources/atool-experiments.txt.
func TestFailureTable(t *testing.T) {
	for message, code := range map[string]contract.Code{
		"   skipping: s.txt                   unable to get password": CodeEncrypted,
		"\n\nBreak signaled":                                               CodeEncrypted,
		"gzip: stdin: unexpected end of file":                              CodeInvalidArchive,
		"gzip: stdin: not in gzip format":                                  CodeInvalidArchive,
		"bzip2: Compressed file ends unexpectedly;":                        CodeInvalidArchive,
		"xz: a.tar.xz: Unexpected end of input":                            CodeInvalidArchive,
		"lzma: (stdin): Unexpected end of input":                           CodeInvalidArchive,
		"lzop: unexpected end of file: a.lzo":                              CodeInvalidArchive,
		"tar: Unexpected EOF in archive":                                   CodeInvalidArchive,
		"cpio: premature end of archive":                                   CodeInvalidArchive,
		"ar: /tmp/j.a: file format not recognized":                         CodeInvalidArchive,
		"ar: /tmp/half.a is not a valid archive":                           CodeInvalidArchive,
		"x/n.txt     bad CRC 172a61ab  (should be 2ee1)":                   CodeInvalidArchive,
		"[j.zip]\n  End-of-central-directory signature not found.  Either": CodeInvalidArchive,
		"warning [empty.zip]:  zipfile is empty":                           CodeInvalidArchive,
		"Open ERROR: Cannot open the file as [7z] archive":                 CodeInvalidArchive,
		"ERROR: Data Error : n.txt":                                        CodeInvalidArchive,
		"\nUnexpected end of archiveatool: unrar ...: non-zero":            CodeInvalidArchive,
		"Something new": contract.Runtime,
		"":              contract.Runtime,
		"tar: x: No space left on device\ntar: Unexpected EOF in archive": contract.Runtime,
		"lzop: cannot execute - No such file or directory":                contract.Runtime,
	} {
		refusal, ok := errors.AsType[*CodeError](mapStderr("a", unexpected(message)))
		if !ok || refusal.Code != code {
			t.Errorf("%q: %v, want %s", message, refusal, code)
		}
	}
	for _, line := range []string{"1 block", "a.zip: extracted to `out' (multiple files in root)", "tar: Removing leading `/' from member names", ""} {
		if got := unexpected(line); got != "" {
			t.Errorf("%q is no failure", got)
		}
	}
}
