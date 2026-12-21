package platform

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func writeSample(path string) error {
	return os.WriteFile(path, []byte("complete"), 0o666)
}

func verifySample(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if string(data) != "complete" {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func TestFileOutputPhysicalParent(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(d+"/real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", d+"/via"); err != nil {
		t.Fatal(err)
	}
	o := FileOutput{Path: d + "/via/../saved.json"}
	if err := o.Check(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(d + "/real")
	if err != nil || len(entries) != 1 {
		t.Fatalf("check wrote files: %v, %v", entries, err)
	}
	var stage string
	n, err := o.Publish(func(path string) error {
		stage = path
		if filepath.Ext(path) != ".json" {
			t.Fatal(path)
		}
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("occupied: %v", err)
		}
		return writeSample(path)
	}, func(r io.Reader) error {
		if err := os.WriteFile(stage, []byte("changed"), 0o600); err != nil {
			return err
		}
		return verifySample(r)
	})
	if err != nil || n != 8 {
		t.Fatalf("publish: %d, %v", n, err)
	}
	if data, err := os.ReadFile(d + "/real/saved.json"); err != nil || string(data) != "complete" {
		t.Fatalf("physical destination: %q, %v", data, err)
	}
	if _, err := os.Stat(d + "/saved.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("lexical destination: %v", err)
	}
	if _, err := os.Stat(stage); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stage remains: %v", err)
	}
	if err := o.Check(); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("occupied: %v", err)
	}
	if err := (FileOutput{Path: d + "/missing/../other"}).Check(); err == nil {
		t.Fatal("missing parent was skipped")
	}
}

func TestFileOutputRefusesInvalidResults(t *testing.T) {
	for name, produce := range map[string]func(string) error{
		"missing":   func(string) error { return nil },
		"empty":     func(p string) error { return os.WriteFile(p, nil, 0o600) },
		"truncated": func(p string) error { return os.WriteFile(p, []byte("com"), 0o600) },
		"directory": func(p string) error { return os.Mkdir(p, 0o700) },
		"fifo":      func(p string) error { return unix.Mkfifo(p, 0o600) },
		"link":      func(p string) error { return os.Symlink("../saved", p) },
		"failed": func(p string) error {
			if err := writeSample(p); err != nil {
				return err
			}
			return io.ErrClosedPipe
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			o := FileOutput{Path: filepath.Join(d, "saved"), Replace: true}
			if err := os.WriteFile(o.Path, []byte("complete"), 0o600); err != nil {
				t.Fatal(err)
			}
			old, err := os.Stat(o.Path)
			if err != nil {
				t.Fatal(err)
			}
			n, err := o.Publish(produce, verifySample)
			if err == nil || n != 0 {
				t.Fatalf("accepted bad output: %d, %v", n, err)
			}
			if name == "truncated" && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal(err)
			}
			if name == "failed" && !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal(err)
			}
			after, err := os.Stat(o.Path)
			if err != nil || !os.SameFile(old, after) {
				t.Fatalf("changed destination: %v", err)
			}
			if entries, err := os.ReadDir(d); err != nil || len(entries) != 1 {
				t.Fatalf("left files: %v %v", entries, err)
			}
		})
	}
}

func TestFileOutputProtectsConcurrentWriter(t *testing.T) {
	for _, replace := range []bool{false, true} {
		d := t.TempDir()
		o := FileOutput{Path: filepath.Join(d, "saved"), Replace: replace}
		_, err := o.Publish(writeSample, func(r io.Reader) error {
			if err := verifySample(r); err != nil {
				return err
			}
			return os.WriteFile(o.Path, []byte("other"), 0o600)
		})
		want := fs.ErrExist
		if replace {
			want = ErrOutputChanged
		}
		if !errors.Is(err, want) {
			t.Fatalf("race: %v", err)
		}
		if data, err := os.ReadFile(o.Path); err != nil || string(data) != "other" {
			t.Fatalf("lost competing file: %q %v", data, err)
		}
	}
}

func TestFileOutputPermissions(t *testing.T) {
	d := t.TempDir()
	o := FileOutput{Path: filepath.Join(d, "saved")}
	if _, err := o.Publish(writeSample, nil); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("missing verifier: %v", err)
	}
	if _, err := o.Publish(func(path string) error {
		if err := writeSample(path); err != nil {
			return err
		}
		return os.Chmod(path, 0o777)
	}, verifySample); err != nil {
		t.Fatal(err)
	}
	reference := filepath.Join(d, "reference")
	if err := os.WriteFile(reference, []byte("content"), 0o666); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(reference)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(o.Path)
	if err != nil || got.Mode().Perm() != want.Mode().Perm() {
		t.Fatalf("got %v want %v: %v", got, want, err)
	}
	if err := os.Chmod(o.Path, 0o640); err != nil {
		t.Fatal(err)
	}
	o.Replace = true
	if _, err := o.Publish(writeSample, verifySample); err != nil {
		t.Fatal(err)
	}
	got, err = os.Stat(o.Path)
	if err != nil || got.Mode().Perm() != 0o640 {
		t.Fatalf("replacement permissions: %v %v", got, err)
	}
}

func TestFileOutputRelativeName(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("-dir", 0o700); err != nil {
		t.Fatal(err)
	}
	o := FileOutput{Path: "-dir/out"}
	_, err := o.Publish(func(p string) error {
		if p[0] == '-' {
			t.Fatalf("looks like a flag: %s", p)
		}
		return writeSample(p)
	}, verifySample)
	if err != nil {
		t.Fatal(err)
	}
}

func TestFileOutputChangedReplacement(t *testing.T) {
	o := FileOutput{Path: filepath.Join(t.TempDir(), "saved"), Replace: true}
	if err := writeSample(o.Path); err != nil {
		t.Fatal(err)
	}
	_, err := o.Publish(writeSample, func(r io.Reader) error {
		if err := verifySample(r); err != nil {
			return err
		}
		return os.Chmod(o.Path, 0o400)
	})
	if !errors.Is(err, ErrOutputChanged) {
		t.Fatalf("changed target: %v", err)
	}
}

func TestFileOutputRejectsPartialVerification(t *testing.T) {
	o := FileOutput{Path: filepath.Join(t.TempDir(), "saved")}
	_, err := o.Publish(writeSample, func(r io.Reader) error {
		_, err := io.CopyN(io.Discard, r, 2)
		return err
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("accepted partial verification: %v", err)
	}
	if _, err := os.Stat(o.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected output: %v", err)
	}
}

func TestFileOutputInvalidDestination(t *testing.T) {
	d := t.TempDir()
	if err := os.Symlink("missing", d+"/link"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{d, d + "/link"} {
		for _, replace := range []bool{false, true} {
			out := FileOutput{Path: path, Replace: replace}
			if err := out.Check(); !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("check %s: %v", path, err)
			}
			if _, err := out.Publish(writeSample, verifySample); !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("publish %s: %v", path, err)
			}
		}
	}
}

func TestFileOutputVanishedReplacement(t *testing.T) {
	o := FileOutput{Path: filepath.Join(t.TempDir(), "saved"), Replace: true}
	if err := writeSample(o.Path); err != nil {
		t.Fatal(err)
	}
	_, err := o.Publish(func(path string) error {
		if err := os.Remove(o.Path); err != nil {
			return err
		}
		return writeSample(path)
	}, verifySample)
	if !errors.Is(err, ErrOutputChanged) {
		t.Fatalf("removed target: %v", err)
	}
}
