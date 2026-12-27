package ouch

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain turns the test binary into a small ouch when a link of that name starts it.
// It speaks tar and gz through the standard library, so the offline tests need no program.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) != "ouch" {
		os.Exit(m.Run())
	}
	if err := fakeOuch(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %s\n", err)
		os.Exit(1)
	}
}

// useFake puts only the fake on PATH. The behavior names one way to fail.
func useFake(t *testing.T, behavior string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(self, filepath.Join(bin, "ouch")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("FAKE_OUCH", behavior)
}

func fakeOuch(args []string) error {
	if args[0] == "--version" {
		if path, ok := strings.CutPrefix(os.Getenv("FAKE_OUCH"), "late-probe:"); ok {
			if b, _ := os.ReadFile(path); string(b) == "LATE" {
				fmt.Println("ouch 0.8.3")
				return nil
			}
			if err := os.WriteFile(path, []byte("LATE"), 0o600); err != nil {
				return err
			}
		}

		fmt.Println("ouch 0.8.3")
		return nil
	}
	behavior, detail, _ := strings.Cut(os.Getenv("FAKE_OUCH"), ":")
	verb := args[slices.IndexFunc(args, func(a string) bool { return a[0] != '-' })]
	option := func(name string) string { return args[slices.Index(args, name)+1] }
	paths := args[slices.Index(args, "--")+1:]
	switch behavior {
	case "fail":
		return fmt.Errorf("%s", detail)
	case "fail-" + verb:
		return fmt.Errorf("%s", detail)
	case "late-" + verb:
		// Another program writes a file of the caller while ouch works.
		if err := os.WriteFile(detail, []byte("LATE"), 0o600); err != nil {
			return err
		}
	case "panic":
		fmt.Fprintln(os.Stderr, "\nthread 'main' (7) panicked at bzip3-0.12.0/src/read.rs:236:43:\nrange end index 9 out of range")
		os.Exit(101)
	case "silent":
		os.Exit(1)
	case "hang":
		_ = os.WriteFile(detail, nil, 0o600)
		time.Sleep(time.Minute)
	case "environment":
		return os.WriteFile(detail, []byte(strings.Join(os.Environ(), "\n")), 0o600)
	}
	switch verb {
	case "compress":
		return fakePack(option("--format"), paths)
	case "list":
		return fakeTar(paths[0], func(h *tar.Header, _ io.Reader) error {
			fmt.Println(h.Name)
			return nil
		}, !slices.Contains(args, "--quiet"))
	}
	dir := option("--dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	if option("--format") == "gz" {
		f, err := os.Open(paths[0])
		if err != nil {
			return err
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("Failed to decompress %s", paths[0])
		}
		return fakeWrite(dir+"/inner", z)
	}
	return fakeTar(paths[0], func(h *tar.Header, r io.Reader) error {
		switch {
		case behavior == "skip" && h.Typeflag == tar.TypeReg:
			return nil
		case behavior == "alter" && h.Typeflag == tar.TypeReg:
			r = strings.NewReader("other bytes")
		}
		if h.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(dir+"/"+h.Name, 0o755); err != nil {
				return err
			}
		} else if err := fakeWrite(dir+"/"+h.Name, r); err != nil {
			return err
		}
		// ouch sets the mode of the archive without a look at the umask.
		return os.Chmod(dir+"/"+h.Name, h.FileInfo().Mode().Perm())
	}, false)
}

func fakeWrite(path string, r io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return err
}

func fakeTar(path string, each func(*tar.Header, io.Reader) error, header bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if header {
		fmt.Printf("Archive: %q\n", path)
	}
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("Failed to decompress %s", path)
		}
		if err := each(h, r); err != nil {
			return err
		}
	}
}

func fakePack(format string, paths []string) error {
	out, err := os.Create(paths[len(paths)-1])
	if err != nil {
		return err
	}
	if format == "gz" {
		data, err := os.ReadFile(paths[0])
		if err != nil {
			return err
		}
		z := gzip.NewWriter(out)
		_, _ = z.Write(data)
		return z.Close()
	}
	w := tar.NewWriter(out)
	for _, input := range paths[:len(paths)-1] {
		if err := w.AddFS(rooted{os.DirFS(filepath.Dir(input)), filepath.Base(input)}); err != nil {
			return err
		}
	}
	return w.Close()
}

// rooted shows only one entry of a folder.
type rooted struct {
	fs.FS
	name string
}

func (r rooted) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(r.FS, name)
	if name == "." {
		entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return e.Name() != r.name })
	}
	return entries, err
}
