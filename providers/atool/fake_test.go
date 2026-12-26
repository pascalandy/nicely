package atool

import (
	"archive/tar"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain turns the test binary into a small atool when a link of that name starts it.
// It stores every archive as a tar, so the offline tests need no program. Each helper is a link that no test starts.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) != "atool" {
		os.Exit(m.Run())
	}
	if err := fakeAtool(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var fakeHelpers = []string{"tar", "gzip", "bzip2", "xz", "lzma", "lzop", "7z", "zip", "unzip", "unrar", "cpio", "cat", "find", "ar", "diff"}

// useFake puts only the fake and its helpers on PATH. The behavior names one way to fail.
func useFake(t *testing.T, behavior string, without ...string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for _, name := range append([]string{"atool"}, fakeHelpers...) {
		if slices.Contains(without, name) {
			continue
		}
		if err := os.Symlink(self, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("FAKE_ATOOL", behavior)
}

func fakeAtool(args []string) error {
	if args[0] == "--version" {
		fmt.Println("atool 0.39.0")
		return nil
	}
	behavior, detail, _ := strings.Cut(os.Getenv("FAKE_ATOOL"), ":")
	cut := slices.Index(args, "--")
	options, paths := args[:cut], args[cut+1:]
	verb, to := "", ""
	for _, o := range options {
		for _, v := range []string{"list", "cat", "diff", "extract", "add", "repack"} {
			if o == "--"+v {
				verb = v
			}
		}
		if dir, ok := strings.CutPrefix(o, "--extract-to="); ok {
			verb, to = "extract-to", dir
		}
	}
	switch behavior {
	case "fail", "fail-" + verb:
		return fmt.Errorf("%s", detail)
	case "warn", "warn-" + verb:
		fmt.Fprintln(os.Stderr, detail)
	case "hang":
		_ = os.WriteFile(detail, nil, 0o600)
		time.Sleep(time.Minute)
	case "environment":
		return os.WriteFile(detail, []byte(strings.Join(append(os.Environ(), options...), "\n")), 0o600)
	case "late-" + verb:
		// Another program writes a file of the caller while atool works.
		if err := os.WriteFile(detail, []byte("LATE"), 0o600); err != nil {
			return err
		}
	case "text-" + verb:
		fmt.Print(detail)
		return nil
	}
	switch verb {
	case "add":
		return fakePack(paths[0], paths[1:])
	case "repack":
		data, err := os.ReadFile(paths[0])
		if err != nil {
			return err
		}
		return os.WriteFile(paths[1], data, 0o600)
	case "extract-to":
		return fakeUnpack(paths[0], to, behavior, paths[1:])
	case "extract":
		return fakeUnpack(paths[0], ".", behavior, paths[1:])
	case "diff":
		fmt.Fprint(os.Stderr, "mkdir Unpack-0001\nmkdir Unpack-0002\n")
		return nil
	}
	return fakeRead(paths[0], func(h *tar.Header, r io.Reader) error {
		if verb == "cat" {
			if slices.Contains(paths[1:], h.Name) {
				_, err := io.Copy(os.Stdout, r)
				return err
			}
			return nil
		}
		kind := map[byte]string{tar.TypeDir: "d", tar.TypeSymlink: "l", tar.TypeLink: "h", tar.TypeFifo: "p"}[h.Typeflag]
		if kind == "" {
			kind = "-"
		}
		name := h.Name
		if h.Typeflag == tar.TypeLink {
			// tar strips the start of a target that leaves the folder.
			for strings.HasPrefix(h.Linkname, "/") || strings.HasPrefix(h.Linkname, "../") {
				_, h.Linkname, _ = strings.Cut(h.Linkname, "/")
			}
			name += " link to " + h.Linkname
		} else if h.Linkname != "" {
			name += " -> " + h.Linkname
		}
		fmt.Printf("%srw-r--r-- me/me %d 2026-12-25 22:38 %s\n", kind, h.Size, name)
		return nil
	})
}

func fakeRead(path string, each func(*tar.Header, io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tar: This does not look like a tar archive")
		}
		if err := each(h, r); err != nil {
			return err
		}
	}
}

func fakeUnpack(path, dir, behavior string, members []string) error {
	return fakeRead(path, func(h *tar.Header, r io.Reader) error {
		if len(members) > 0 && !slices.Contains(members, h.Name) || behavior == "skip" && h.Typeflag == tar.TypeReg {
			return nil
		}
		if behavior == "alter" {
			r = strings.NewReader("other bytes")
		}
		to := dir + "/" + h.Name
		switch h.Typeflag {
		case tar.TypeDir:
			return os.MkdirAll(to, 0o755)
		case tar.TypeSymlink:
			return os.Symlink(h.Linkname, to)
		case tar.TypeLink:
			return os.Link(dir+"/"+h.Linkname, to)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		f, err := os.Create(to)
		if err != nil {
			return err
		}
		if _, err = io.Copy(f, r); err != nil {
			return err
		}
		return os.Chmod(to, h.FileInfo().Mode().Perm())
	})
}

func fakePack(output string, inputs []string) error {
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	w := tar.NewWriter(f)
	for _, input := range inputs {
		err := filepath.Walk(input, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			link, _ := os.Readlink(path)
			h, err := tar.FileInfoHeader(info, link)
			if err != nil {
				return err
			}
			if h.Name = path; info.IsDir() {
				h.Name += "/"
			}
			if err := w.WriteHeader(h); err != nil || !info.Mode().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			if err == nil {
				_, err = w.Write(data)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return w.Close()
}
