package atool

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// useReal runs a test against the installed atool. The fake covers each code without it.
func useReal(t *testing.T) {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed atool")
	}
}

var bundles = []string{"tar", "tar.gz", "tgz", "tar.bz2", "tar.xz", "tar.lzma", "tar.lzo", "tar.7z", "cpio", "zip", "jar", "7z"}

func project(t *testing.T, links bool) {
	t.Helper()
	inFolder(t, map[string]string{
		"p/a.txt": "alpha\n", "p/sub/b.txt": strings.Repeat("beta\n", 4000), "p/.hidden": "h", "p/empty/": "", "p/zero": "",
		"p/é b.txt": "accent", "p/s*.x": "star", "p/s1.x": "one", "p/q[1].t": "q", "one.txt": strings.Repeat("one line\n", 500), "-dash.txt": "dash", "@at.txt": "at",
	})
	if links {
		if err := os.Symlink("a.txt", "p/link"); err != nil {
			t.Fatal(err)
		}
		write(t, map[string]string{"p/n\nl": "line end"})
	}
}

func TestRealBundles(t *testing.T) {
	useReal(t)
	for _, ext := range bundles {
		t.Run(ext, func(t *testing.T) {
			links := strings.HasPrefix(ext, "t") || ext == "cpio"
			project(t, links)
			files, n := 10, 0
			if links {
				files, n = 11, 1
			}
			all := map[string]any{"files": files, "folders": 3, "links": n}
			line := "create o." + ext + " p -dash.txt @at.txt"
			wants(t, done(t, line, flags{"dry-run": "true"}), all)
			wants(t, done(t, line, nil), all)
			wants(t, done(t, "list o."+ext, nil), all)
			wants(t, done(t, "extract o."+ext, nil), map[string]any{"files": files, "links": n, "folders_made": 1})
			wants(t, done(t, "extract-to new o."+ext, nil), map[string]any{"files": files, "links": n, "folders_made": 0, "creates_folder": true})
			if read(t, "new/p/sub/b.txt") != strings.Repeat("beta\n", 4000) || read(t, "new/-dash.txt") != "dash" || read(t, "new/p/é b.txt") != "accent" || read(t, "new/p/s*.x") != "star" {
				t.Fatal("the content differs")
			}
			if ext == "cpio" {
				refuses(t, "extract o.cpio", flags{"member": "p/a.txt", "into": "m"}, client.CodeUnsupported, contract.ExitUsage)
				return
			}
			wants(t, done(t, "cat o."+ext+" p/a.txt", nil), map[string]any{"text": "alpha\n", "lines": 1})
			wants(t, done(t, "extract o."+ext, flags{"member": "p/sub", "into": "m"}), map[string]any{"files": 1, "folders_made": 0})
			wants(t, done(t, "extract o."+ext, flags{"member": "p/a.txt,p/zero", "into": "m2"}), map[string]any{"files": 2})
			noStage(t)
		})
	}
}

func TestRealStreams(t *testing.T) {
	useReal(t)
	for _, ext := range []string{"gz", "bz2", "xz", "lzma", "lzo"} {
		t.Run(ext, func(t *testing.T) {
			project(t, false)
			done(t, "create one.txt."+ext+" one.txt", nil)
			wants(t, done(t, "extract one.txt."+ext, flags{"into": "new"}), map[string]any{"files": 1, "bytes": int64(4500), "folders_made": 0})
			if read(t, "new/one.txt") != read(t, "one.txt") {
				t.Fatal("the content differs")
			}
			done(t, "extract-to dir one.txt."+ext, nil)
			if ext != "lzo" {
				wants(t, done(t, "cat one.txt."+ext, nil), map[string]any{"lines": 500})
			}
			done(t, "repack one.txt."+ext+" two.zip", nil)
			whole := read(t, "one.txt."+ext)
			for _, cut := range []string{whole[:0], whole[:5], whole[:len(whole)/2], whole[:len(whole)-1], "junk junk junk junk junk junk"} {
				write(t, map[string]string{"cut." + ext: cut})
				refuses(t, "extract cut."+ext, flags{"into": "x"}, client.CodeInvalidArchive, contract.ExitUsage)
			}
		})
	}
}

// TestRealDamage cuts and changes each format. atool itself exits 0 on several of these files.
func TestRealDamage(t *testing.T) {
	useReal(t)
	for _, ext := range append([]string{"a"}, bundles...) {
		t.Run(ext, func(t *testing.T) {
			project(t, false)
			done(t, "create o."+ext+" one.txt -dash.txt", nil)
			whole := read(t, "o."+ext)
			cuts := []int{0, 5, 30, len(whole) / 3, len(whole) / 2, len(whole) * 3 / 4, len(whole) - 1}
			switch ext {
			case "cpio":
				// The rest of the last block is padding.
				cuts = cuts[:6]
			case "tar":
				// Empty blocks fill the last quarter, so that cut loses nothing.
				cuts[5] = 5632
			}
			damaged := []string{strings.Repeat("junk ", 300)}
			for _, size := range cuts {
				damaged = append(damaged, whole[:size])
			}
			for i, content := range damaged {
				write(t, map[string]string{"cut." + ext: content})
				out := run(t, "extract cut."+ext, flags{"into": "x"})
				if got := registry(t).Decide(out).Lead; got != client.CodeInvalidArchive {
					t.Errorf("case %d with %d of %d bytes: %q %+v", i, len(content), len(whole), got, out.Errors)
				}
			}
			noStage(t)
		})
	}
}

func TestRealRepack(t *testing.T) {
	useReal(t)
	for _, from := range []string{"tar.gz", "zip", "7z", "cpio", "tar"} {
		t.Run(from, func(t *testing.T) {
			project(t, false)
			done(t, "create o."+from+" p", nil)
			for _, to := range bundles {
				if to == from || (to == "tgz" && from == "tar.gz") {
					continue
				}
				wants(t, done(t, "repack o."+from+" new."+to, nil), map[string]any{"files": 8, "folders": 3})
				wants(t, done(t, "diff o."+from+" new."+to, nil), map[string]any{"identical": true, "changed": 0})
			}
		})
	}
	project(t, true)
	done(t, "create o.tar.gz p", nil)
	wants(t, done(t, "repack o.tar.gz o.tar.xz", nil), map[string]any{"links": 1})
	refuses(t, "repack o.tar.gz o.zip", nil, client.CodeUnsupported, contract.ExitUsage)
	wants(t, done(t, "repack-each o.tar.gz", flags{"format": "tar.bz2", "into": "."}), map[string]any{"count": 1})
	wants(t, done(t, "create-each p one.txt", flags{"format": "tar"}), map[string]any{"count": 2, "files": 10})
}

func TestRealDiff(t *testing.T) {
	useReal(t)
	project(t, true)
	done(t, "create a.tar.gz p", nil)
	write(t, map[string]string{"p/a.txt": "alpha\n-- more\n++ more\n", "p/new": "x", "p/zero": "\x00"})
	for old, to := range map[string]string{"p/s1.x": "", "p/link": "nowhere"} {
		if err := os.Remove(old); err != nil {
			t.Fatal(err)
		}
		if to != "" {
			if err := os.Symlink(to, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	done(t, "create b.tar.xz p", nil)
	got := done(t, "diff a.tar.gz b.tar.xz", nil)
	wants(t, got, map[string]any{"identical": false, "changed": 3, "only_first": 1, "only_second": 1, "lines_added": 2, "lines_removed": 0})
	if text := got["diff"].(string); strings.Contains(text, "Unpack-") || !strings.Contains(text, "+++ second/p/a.txt") {
		t.Errorf("diff: %s", text)
	}
	wants(t, done(t, "diff b.tar.xz a.tar.gz", nil), map[string]any{"lines_added": 0, "lines_removed": 2})
}

func TestRealSpecialCases(t *testing.T) {
	useReal(t)
	project(t, false)
	stored := done(t, "create l0.7z one.txt", flags{"level": "0"})["bytes_written"].(int64)
	small := done(t, "create l9.7z one.txt", flags{"level": "9"})["bytes_written"].(int64)
	if small >= stored {
		t.Errorf("sizes: %d %d", small, stored)
	}
	done(t, "create odd.bin one.txt", flags{"format": "tar.gz"})
	wants(t, done(t, "list odd.bin", flags{"format": "tar.gz"}), map[string]any{"count": 1})
	wants(t, done(t, "extract l0.7z", flags{"into": "x", "subdir": "true"}), map[string]any{"folders_made": 1, "folders": 1})
	if read(t, "x/l0/one.txt") != read(t, "one.txt") {
		t.Error("the content differs")
	}
	// An absolute input keeps only its last name, and a local one keeps its folders.
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"tar", "zip", "7z", "cpio"} {
		done(t, "create abs."+ext+" "+dir+"/p/sub", nil)
		wants(t, done(t, "extract-to abs-"+ext+" abs."+ext, nil), map[string]any{"files": 1, "folders": 1})
		if read(t, "abs-"+ext+"/sub/b.txt") == "" {
			t.Error("no content")
		}
	}
	for _, ext := range []string{"tar", "zip", "7z"} {
		done(t, "create deep."+ext+" p/sub/b.txt", nil)
		wants(t, done(t, "cat deep."+ext+" p/sub/b.txt", nil), map[string]any{"lines": 4000})
	}
	done(t, "create p/in.tar p", nil)
	// A Z file by hand, since no helper here writes one.
	write(t, map[string]string{"z.Z": "\x1f\x9d\x90\x73\x14\x00"})
	wants(t, done(t, "cat z.Z", nil), map[string]any{"text": "s\n"})
	done(t, "extract z.Z", nil)
}

func TestRealModes(t *testing.T) {
	useReal(t)
	project(t, false)
	if err := os.Chmod("p/a.txt", 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("p/sub", 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod("p/sub", 0o755) }()
	defer syscall.Umask(syscall.Umask(0o077))
	for _, ext := range []string{"tar", "zip", "7z", "cpio"} {
		done(t, "create o."+ext+" p", nil)
		done(t, "extract-to x-"+ext+" o."+ext, nil)
		for _, name := range []string{"o." + ext, "x-" + ext, "x-" + ext + "/p", "x-" + ext + "/p/a.txt"} {
			info, err := os.Stat(name)
			if err != nil || info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %v %v", name, info, err)
			}
		}
		_ = os.Chmod("x-"+ext+"/p/sub", 0o755)
	}
}
