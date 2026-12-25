package ouch

import (
	"archive/tar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/ouch/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// useReal runs a test against the installed ouch. The fake covers each code without it.
func useReal(t *testing.T) {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed ouch")
	}
	if _, err := exec.LookPath("ouch"); err != nil {
		t.Fatal("ouch is not installed")
	}
}

var project = map[string]string{
	"p/a.txt": "alpha\n", "p/sub/b.txt": strings.Repeat("beta\n", 4000), "p/.hidden": "h", "p/.gitignore": "*.log\n",
	"p/x.log": "log", "p/empty/": "", "p/zero": "", "one.txt": strings.Repeat("one line\n", 500), "-dash.txt": "dash",
}

func linked(t *testing.T) {
	t.Helper()
	inFolder(t, project)
	for link, target := range map[string]string{"p/link": "a.txt", "p/dir": "sub"} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod("p/a.txt", 0o750); err != nil {
		t.Fatal(err)
	}
}

func TestRealArchives(t *testing.T) {
	useReal(t)
	for _, name := range []string{"o.tar", "o.zip", "o.tar.gz", "o.tgz", "o.tar.bz2", "o.tar.bz3", "o.tar.lz4", "o.tar.xz", "o.tar.lzma", "o.tar.lz", "o.tar.sz", "o.tar.zst", "o.tar.br", "o.tar.gz.xz", "o.zip.gz", "o.cbz"} {
		t.Run(name, func(t *testing.T) {
			linked(t)
			wants(t, done(t, "compress "+name+" p ./-dash.txt", nil), map[string]any{"files": 7, "folders": 3, "links": 2, "skipped": 0})
			wants(t, done(t, "decompress new "+name, nil), map[string]any{"files": 7, "folders": 3, "links": 2, "creates_folder": true, "replaced": 0})
			target, _ := os.Readlink("new/p/link")
			info, err := os.Stat("new/p/a.txt")
			if err != nil || info.Mode().Perm() != 0o750 || target != "a.txt" || read(t, "new/p/sub/b.txt") != project["p/sub/b.txt"] || read(t, "new/-dash.txt") != "dash" {
				t.Fatalf("the content differs: %v %v %q", info, err, target)
			}
			wants(t, done(t, "list "+name, nil), map[string]any{"count": 12, "files": 7, "folders": 3, "links": 2})
			wants(t, done(t, "tree "+name, nil), map[string]any{"lines": 12, "depth": 3})
			noStage(t)
		})
	}
}

func TestRealStreams(t *testing.T) {
	useReal(t)
	for _, ext := range []string{"gz", "bz", "bz2", "bz3", "lz4", "xz", "lzma", "lz", "sz", "zst", "br", "gz.xz"} {
		t.Run(ext, func(t *testing.T) {
			linked(t)
			done(t, "compress one.txt."+ext+" one.txt", nil)
			done(t, "compress -out."+ext+" -dash.txt", nil)
			wants(t, done(t, "decompress new one.txt."+ext+" -out."+ext, nil), map[string]any{"files": 2, "bytes": int64(4504)})
			if read(t, "new/one.txt") != project["one.txt"] || read(t, "new/-out") != "dash" {
				t.Fatal("the content differs")
			}
			if ext != "sz" {
				done(t, "compress zero."+ext+" p/zero", nil)
				wants(t, done(t, "decompress z zero."+ext, nil), map[string]any{"files": 1, "bytes": int64(0)})
			}
			refuses(t, "list one.txt."+ext, nil, client.CodeNotListable, contract.ExitUsage)
		})
	}
}

// TestRealCuts cuts each format at many lengths. ouch itself exits 0 on several of them.
func TestRealCuts(t *testing.T) {
	useReal(t)
	for _, name := range []string{"o.tar", "o.zip", "o.7z", "o.tar.gz", "o.tar.lz4", "o.tar.lz", "o.tar.lzma", "o.tar.zst", "o.gz", "o.bz2", "o.bz3", "o.lz4", "o.xz", "o.lz", "o.lzma", "o.zst", "o.br"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := func(name string) string { return dir + "/" + name }
			for file, content := range map[string]string{"s": "some lines\nof text\n", "s2": "more text\n"} {
				if err := os.WriteFile(path(file), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			inputs := path("s")
			if strings.Count(name, ".") > 1 || strings.HasSuffix(name, "tar") || strings.HasSuffix(name, "zip") || strings.HasSuffix(name, "7z") {
				inputs += " " + path("s2")
			}
			done(t, "compress "+path(name)+" "+inputs, nil)
			whole := read(t, path(name))
			for _, size := range []int{0, 5, 11, len(whole) / 3, len(whole) / 2, len(whole) * 3 / 4, len(whole) - 1024, len(whole) - 512, len(whole) - 8, len(whole) - 4, len(whole) - 1} {
				if size < 0 || (strings.HasSuffix(name, ".lzma") && size == len(whole)-1) {
					// The last byte of an lzma stream carries no content.
					continue
				}
				if err := os.WriteFile(path("cut."+strings.TrimPrefix(name, "o.")), []byte(whole[:size]), 0o600); err != nil {
					t.Fatal(err)
				}
				out := run(t, "decompress "+path("new")+" "+path("cut."+strings.TrimPrefix(name, "o.")), nil)
				if got := registry(t).Decide(out).Lead; got != client.CodeInvalidArchive {
					t.Errorf("cut at %d of %d: %q %+v", size, len(whole), got, out.Errors)
				}
			}
			if _, err := os.Lstat(path("new")); err == nil {
				t.Error("a cut archive wrote its folder")
			}
		})
	}
}

func TestRealOptions(t *testing.T) {
	useReal(t)
	linked(t)
	wants(t, done(t, "compress h.tar p", map[string]string{"skip-hidden": "true"}), map[string]any{"files": 4, "skipped": 2})
	wants(t, done(t, "compress g.zip p", map[string]string{"gitignore": "true"}), map[string]any{"files": 5, "skipped": 1})
	wants(t, done(t, "compress s.tar p", map[string]string{"follow-symlinks": "true"}), map[string]any{"files": 8, "folders": 4, "links": 0})
	wants(t, done(t, "compress s.7z p", map[string]string{"follow-symlinks": "true"}), map[string]any{"files": 8, "folders": 4, "links": 0})
	refuses(t, "compress n.7z p", nil, client.CodeUnsupportedInput, contract.ExitUsage)
	refuses(t, "compress n.sz p/zero", nil, client.CodeUnsupportedInput, contract.ExitUsage)
	fast := done(t, "compress f.gz one.txt", map[string]string{"fast": "true"})["bytes_written"].(int64)
	stored := done(t, "compress l.gz one.txt", map[string]string{"level": "0"})["bytes_written"].(int64)
	slow := done(t, "compress w.gz one.txt", map[string]string{"slow": "true"})["bytes_written"].(int64)
	if slow > fast || fast >= stored {
		t.Errorf("sizes: slow %d, fast %d, stored %d", slow, fast, stored)
	}
	// An output inside its own input folder works, because the private work lies elsewhere.
	wants(t, done(t, "compress p/in.tar p", nil), map[string]any{"files": 6})
	wants(t, done(t, "compress odd.bin one.txt", map[string]string{"format": "tar.gz"}), map[string]any{"format": "tar.gz"})
	wants(t, done(t, "list odd.bin", map[string]string{"format": "tar.gz"}), map[string]any{"count": 1})
	refuses(t, "decompress big s.tar", map[string]string{"max-bytes": "100"}, client.CodeTooLarge, contract.ExitUsage)
	wants(t, done(t, "list h.tar g.zip", nil), map[string]any{"count": 19})
}

func TestRealMerge(t *testing.T) {
	useReal(t)
	linked(t)
	done(t, "compress p.tar p", nil)
	done(t, "compress one.txt.gz one.txt", nil)
	write(t, map[string]string{"new/p/a.txt": "mine", "new/other": "kept"})
	refuses(t, "decompress new p.tar", nil, contract.ConfirmationRequired, contract.ExitUsage)
	if read(t, "new/p/a.txt") != "mine" {
		t.Fatal("a refusal changed the file")
	}
	wants(t, done(t, "decompress new/ p.tar one.txt.gz", map[string]string{"force": "true"}), map[string]any{"replaced": 1, "creates_folder": false, "files": 7})
	if read(t, "new/p/a.txt") != "alpha\n" || read(t, "new/other") != "kept" || read(t, "new/one.txt") != project["one.txt"] {
		t.Fatal("the merge differs")
	}
	// A folder of the archive never goes through a link of the target folder.
	if err := os.Symlink(t.TempDir(), "q"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("into", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("q", "into/p"); err != nil {
		t.Fatal(err)
	}
	refuses(t, "decompress into p.tar", map[string]string{"force": "true"}, contract.UsageInvalid, contract.ExitUsage)
	noStage(t)
}

func TestRealOddMembers(t *testing.T) {
	useReal(t)
	inFolder(t, nil)
	make := func(name string, headers ...tar.Header) {
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w := tar.NewWriter(f)
		for _, h := range headers {
			h.Mode = 0o644
			if err := w.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(strings.Repeat("x", int(h.Size))))
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	make("up.tar", tar.Header{Name: "ok", Size: 2}, tar.Header{Name: "../up.txt", Size: 2})
	refuses(t, "decompress out up.tar", nil, client.CodeUnsafeArchive, contract.ExitUsage)
	make("pipe.tar", tar.Header{Name: "pipe", Typeflag: tar.TypeFifo})
	refuses(t, "decompress out pipe.tar", nil, client.CodeUnsafeArchive, contract.ExitUsage)
	make("odd.tar", tar.Header{Name: "/abs", Size: 1}, tar.Header{Name: "./dot", Size: 1}, tar.Header{Name: "a -> b\tc", Size: 1},
		tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "dot"}, tar.Header{Name: "deep/er/x", Size: 1})
	wants(t, done(t, "decompress out odd.tar", nil), map[string]any{"files": 5, "folders": 2})
	if read(t, "out/abs") != "x" || read(t, "out/a -> b\tc") != "x" {
		t.Fatal("the content differs")
	}
	kinds := ""
	for _, e := range done(t, "list odd.tar", nil)["entries"].([]client.Entry) {
		kinds += e.Kind + " "
	}
	if kinds != "file file file hardlink file " {
		t.Fatalf("kinds: %s", kinds)
	}
	if left, _ := filepath.Glob("../up.txt"); len(left) != 0 {
		t.Fatal("a member left the folder")
	}
}

func TestRealZipWithAnotherSize(t *testing.T) {
	useReal(t)
	inFolder(t, map[string]string{"a": strings.Repeat("x", 600)})
	done(t, "compress o.zip a", nil)
	size := string([]byte{0x58, 0x02, 0, 0})
	write(t, map[string]string{"bad.zip": strings.ReplaceAll(read(t, "o.zip"), size, string([]byte{0xbc, 0x02, 0, 0}))})
	refuses(t, "decompress out bad.zip", nil, client.CodeInvalidArchive, contract.ExitUsage)
}
