package ouch

import (
	"archive/tar"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/ouch/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

var force = map[string]string{"force": "true"}

// A file that another program writes during the work is not the one that --force allows.
func TestLateWriterIsKept(t *testing.T) {
	inFolder(t, map[string]string{"a.txt": "a", "d/a.txt": "old"})
	useFake(t, "")
	done(t, "compress in.tar a.txt", nil)
	for _, tc := range []struct{ line, behavior, late, before string }{
		{"compress out.tar a.txt", "late-compress:out.tar", "out.tar", "old"},
		{"compress out.tar a.txt", "late-probe:out.tar", "out.tar", "old"},
		{"compress new.tar a.txt", "late-compress:new.tar", "new.tar", ""},
		{"decompress d in.tar", "late-decompress:d/a.txt", "d/a.txt", "old"},
		{"decompress d in.tar", "late-probe:d/a.txt", "d/a.txt", "old"},
	} {
		if tc.before != "" {
			write(t, map[string]string{tc.late: tc.before})
		}
		time.Sleep(20 * time.Millisecond) // The change time of a file has steps of some milliseconds.
		useFake(t, tc.behavior)
		refuses(t, tc.line, force, client.CodeOutputConflict, contract.ExitRuntime)
		if got := read(t, tc.late); got != "LATE" {
			t.Errorf("%s: the file holds %q", tc.line, got)
		}
	}
}

// ouch gives each member the mode of the archive. The umask of the caller must win, and a replaced file keeps its mode.
func TestModes(t *testing.T) {
	inFolder(t, nil)
	useFake(t, "")
	f, err := os.Create("in.tar")
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(f)
	for _, h := range []tar.Header{{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}, {Name: "d/run", Mode: 0o755}, {Name: "d/x", Mode: 0o666}} {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	modes := func(folder string, want ...os.FileMode) {
		for i, name := range []string{"/d", "/d/run", "/d/x"} {
			info, err := os.Stat(folder + name)
			if err != nil || info.Mode().Perm() != want[i] {
				t.Errorf("%s: %v %v, want %o", folder+name, info, err, want[i])
			}
		}
	}
	defer syscall.Umask(syscall.Umask(0o022))
	done(t, "decompress open in.tar", nil)
	modes("open", 0o755, 0o755, 0o644)
	syscall.Umask(0o077)
	done(t, "decompress closed in.tar", nil)
	modes("closed", 0o700, 0o700, 0o600)
	if err := os.Mkdir("there", 0o700); err != nil {
		t.Fatal(err)
	}
	done(t, "decompress there in.tar", nil)
	modes("there", 0o700, 0o700, 0o600)
	syscall.Umask(0o022)
	done(t, "decompress closed in.tar", force)
	modes("closed", 0o700, 0o700, 0o600)
	done(t, "compress o.tar open", nil)
}

func TestPathsKeepTheirMeaning(t *testing.T) {
	inFolder(t, map[string]string{"real/nested/": "", "-dash.txt": "dash", "a.txt": "a"})
	useFake(t, "")
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []string{"true", "false"} {
		flags := map[string]string{"dry-run": dry}
		done(t, "compress link/../o.tar a.txt", flags)
		done(t, "compress -o.tar -dash.txt", flags)
	}
	for _, dry := range []string{"true", "false"} {
		flags := map[string]string{"dry-run": dry}
		done(t, "decompress link/../new link/../o.tar", flags)
		done(t, "decompress -new -o.tar", flags)
	}
	if read(t, "real/new/a.txt") != "a" || read(t, "-new/-dash.txt") != "dash" {
		t.Error("the content differs")
	}
	noStage(t)
}

// A folder name can hold any byte.
func TestFolderNameThatIsNoUTF8(t *testing.T) {
	inFolder(t, nil)
	useFake(t, "")
	name := "n\xff"
	if err := os.Mkdir(name, 0o700); err != nil {
		t.Skip("this file system refuses a name that is not UTF-8")
	}
	write(t, map[string]string{name + "/f": "x"})
	f, err := os.Create("in.tar")
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(f)
	for _, h := range []tar.Header{{Name: name + "/", Typeflag: tar.TypeDir, Mode: 0o700, Format: tar.FormatGNU}, {Name: name + "/f", Mode: 0o600, Format: tar.FormatGNU}} {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	wants(t, done(t, "decompress out in.tar", nil), map[string]any{"files": 1, "folders": 1})
	if entries, err := os.ReadDir("out/" + name); err != nil || len(entries) != 1 || strings.Contains(entries[0].Name(), "ncly") {
		t.Errorf("%v %v", entries, err)
	}
}
