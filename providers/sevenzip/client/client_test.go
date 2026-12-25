package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// source reads an output of the real 7z 26.06 that the inventory pins.
func source(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "sources", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func code(err error) contract.Code {
	var own *Error
	if errors.As(err, &own) {
		return own.Code
	}
	return ""
}

func TestCapabilitiesOfTheRealTool(t *testing.T) {
	all, err := parseCapabilities(source(t, "7z-formats.txt"))
	if err != nil {
		t.Fatal(err)
	}
	creates := map[string]bool{}
	for _, f := range all.Formats {
		if f.Create {
			creates[f.Name] = true
		}
	}
	for _, name := range []string{"7z", "zip", "tar", "wim", "gzip", "bzip2", "xz", "Hash"} {
		if !creates[name] {
			t.Errorf("%s is not creatable", name)
		}
	}
	if len(creates) != 8 || len(all.Formats) != 61 || len(all.Codecs) != 25 || len(all.Hashes) != 10 {
		t.Errorf("%d created, %d formats, %d codecs, %d hashes", len(creates), len(all.Formats), len(all.Codecs), len(all.Hashes))
	}
	if _, err := parseCapabilities("Formats:\n nonsense\n"); code(err) != contract.Runtime {
		t.Errorf("a drifted table gave %v", err)
	}
}

func TestSpeedAndSummaryOfTheRealTool(t *testing.T) {
	runs := source(t, "7z-runs.txt")
	if s, err := parseSpeed([]byte(runs)); err != nil || s.Rating == 0 || s.CompressRate == 0 || s.DecompressRating == 0 {
		t.Errorf("%+v %v", s, err)
	}
	if n, err := added([]byte(runs)); err != nil || n != (Counts{Files: 3, Folders: 1, Bytes: 25}) {
		t.Errorf("%+v %v", n, err)
	}
	if _, err := summary([]byte("\nSize:       6\n")); code(err) != contract.Runtime {
		t.Errorf("a test without its verdict gave %v", err)
	}
}

func TestListingRefusesDrift(t *testing.T) {
	const head = "\n--\nPath = x\nType = zip\nComment = \n{\nType = tar\n}\n\n----------\n"
	l, err := parseListing(head + "Path = a_Path = b\nSize = 3\nPacked Size = \nFolder = -\nEncrypted = +\nComment = \n{\nx\n\nPath = z\n}\n\n")
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Path != "a_Path = b" || l.Entries[0].Packed != -1 || !l.Encrypted() {
		t.Errorf("%+v %v", l, err)
	}
	l, err = parseListing(head + "Path = a\nSize = 0\nAttributes = RD dr-x------\n\nPath = D\nSize = 0\nAttributes = RA -r--------\n\n")
	if err != nil || !l.Entries[0].Folder || l.Entries[1].Folder {
		t.Errorf("a folder that refuses writes: %+v %v", l, err)
	}
	for _, body := range []string{"Path = a\n\n", "Path = a\nSize = x\n\n", "Path = a\nSize = 1\nnoise\n\n"} {
		if _, err := parseListing(head + body); code(err) != contract.Runtime {
			t.Errorf("%q gave %v", body, err)
		}
	}
}

func TestHashTable(t *testing.T) {
	table := "\nCRC32             Size  Name\n-------- -------------  ------------\n                         d/\n363A3020             6  a b.txt\n-------- -------------  ------------\n"
	files, err := parseHashes(table+"\nFolders: 1\nFiles: 1\nSize: 6\n", 8)
	if err != nil || len(files) != 1 || files[0] != (Hashed{"a b.txt", "363a3020", 6}) {
		t.Errorf("%+v %v", files, err)
	}
	if _, err := parseHashes(table+"\nFiles: 2\n", 8); code(err) != contract.Runtime {
		t.Errorf("a lost row gave %v", err)
	}
}

func TestStagedRefusesALinkThatLeaves(t *testing.T) {
	for to, safe := range map[string]bool{"a.txt": true, "../d/a.txt": true, "../../x": false, "/etc": false, "l/../../../x": false, "..": true} {
		stage := t.TempDir()
		if err := errors.Join(os.Mkdir(stage+"/d", 0o700), os.Symlink(to, stage+"/d/l")); err != nil {
			t.Fatal(err)
		}
		if _, err := staged(stage, false); (err == nil) != safe {
			t.Errorf("%s: %v", to, err)
		}
	}
}

func TestInFolderTakesBackAPartialWrite(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(folder+"/b", []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := inFolder(folder, func(stage string) (content, error) {
		return content{names: []string{"a", "b"}}, errors.Join(os.WriteFile(stage+"/a", nil, 0o600), os.WriteFile(stage+"/b", nil, 0o600))
	})
	entries, _ := os.ReadDir(folder)
	if code(err) != CodeOutputExists || len(entries) != 1 {
		t.Errorf("%v left %v", err, entries)
	}
}

func TestExistingLinkCannotMoveAWrite(t *testing.T) {
	outside, folder := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, folder+"/d"); err != nil {
		t.Fatal(err)
	}
	err := inFolder(folder, func(stage string) (content, error) {
		return content{names: []string{"d", "d/x"}}, errors.Join(os.Mkdir(stage+"/d", 0o700), os.WriteFile(stage+"/d/x", nil, 0o600))
	})
	if entries, _ := os.ReadDir(outside); err == nil || len(entries) != 0 {
		t.Errorf("%v wrote %v", err, entries)
	}
}

func TestStoredName(t *testing.T) {
	for input, want := range map[string]string{"./d/": "d", "d/e": "d/e", "/x/y": "y", "../w/a": "a", "d/.": ".", ".": "."} {
		if got := stored(input); got != want {
			t.Errorf("%s: %s, want %s", input, got, want)
		}
	}
	if strings.Contains((ChangeRequest{}).rules(), "q0") {
		t.Error("an update without --sync deletes")
	}
}

func TestUnsafeEntryNamesTheEntry(t *testing.T) {
	for line, want := range map[string]string{
		"ERROR: Dangerous link path was ignored : l : ..":                                          "l",
		"ERROR: Cannot create hard link : errno=2 : No such file or directory : s/h : /etc/passwd": "s/h",
		"ERROR: Cannot open output file : errno=20 : Not a directory : s/l/pwn":                    "s/l/pwn",
	} {
		if m := unsafeEntry.FindStringSubmatch("x\n" + line + "\n"); m == nil || m[1] != want {
			t.Errorf("%s: %q", line, m)
		}
	}
}

func TestPathsAreTidy(t *testing.T) {
	for path, want := range map[string]string{
		"a//b": "a/b", "a/./b": "a/b", "./a": "a", ".//a": "a", "//a///b//": "/a/b/", "a/.": "a/.", ".": ".", "./": ".", ".//": ".", "././": ".", "": "", "/": "/", "link/../a": "link/../a", "a": "a", ".x/..y": ".x/..y",
	} {
		if got := tidy(path); got != want {
			t.Errorf("%q: %q, want %q", path, got, want)
		}
	}
}

// An old archive can hold names in another encoding than UTF-8.
func TestFolderNameThatIsNoUTF8(t *testing.T) {
	folder := t.TempDir()
	name := "caf\xe9"
	if err := os.Mkdir(folder+"/"+name+"-probe", 0o700); err != nil {
		t.Skip("this file system refuses a name that is not UTF-8")
	}
	err := inFolder(folder+"/new", func(stage string) (content, error) {
		if err := errors.Join(os.MkdirAll(stage+"/"+name+"/in", 0o700), os.WriteFile(stage+"/"+name+"/in/f", []byte("x"), 0o600), os.Chmod(stage+"/"+name+"/in", 0o500)); err != nil {
			return content{}, err
		}
		return staged(stage, false)
	})
	info, statErr := os.Stat(folder + "/new/" + name + "/in")
	if data, readErr := os.ReadFile(folder + "/new/" + name + "/in/f"); err != nil || statErr != nil || readErr != nil || string(data) != "x" || info.Mode().Perm() != 0o500 {
		t.Errorf("%v %v %v %q", err, statErr, readErr, data)
	}
	if entries, _ := os.ReadDir(folder + "/new"); len(entries) != 1 {
		t.Errorf("the private folder stays: %v", entries)
	}
	_ = os.Chmod(folder+"/new/"+name+"/in", 0o700)
}
