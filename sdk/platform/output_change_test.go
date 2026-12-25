package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// rewrite changes the bytes of an existing file without a new inode.
func rewrite(t *testing.T, path, content string, flag int) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|flag, 0)
	if err == nil {
		_, err = f.WriteString(content)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		t.Fatal(err)
	}
}

// waitTick returns once a write gets another time than path has. Some kernels give one time to every change
// of a few milliseconds.
func waitTick(t *testing.T, path string) {
	t.Helper()
	probe := filepath.Join(t.TempDir(), "probe")
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if err := os.WriteFile(probe, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if changeTime(status(t, probe)) != changeTime(status(t, path)) {
			return
		}
	}
	t.Fatal("the clock of the file system does not move")
}

func TestFileOutputKeepsTheWorkOfAnotherWriter(t *testing.T) {
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	for name, change := range map[string]func(t *testing.T, path string){
		"append in place":    func(t *testing.T, path string) { rewrite(t, path, " and more", os.O_APPEND) },
		"same size in place": func(t *testing.T, path string) { rewrite(t, path, "OTHER", 0) },
		// Only the change time tells this file from the old one. A reused inode with a kept time looks the same.
		"same size and time": func(t *testing.T, path string) {
			rewrite(t, path, "OTHER", 0)
			if err := os.Chtimes(path, past, past); err != nil {
				t.Fatal(err)
			}
		},
		// These two write no byte, but the guard cannot tell them from a write. It refuses rather than lose one.
		"touch": func(t *testing.T, path string) {
			if err := os.Chtimes(path, past, past); err != nil {
				t.Fatal(err)
			}
		},
		"hard link": func(t *testing.T, path string) {
			if err := os.Link(path, path+".link"); err != nil {
				t.Fatal(err)
			}
		},
		// The second new file can get the inode that the first rename freed, as on ext4. It keeps the old time.
		"replaced twice": func(t *testing.T, path string) {
			before := inode(t, path)
			for range 2 {
				if err := os.WriteFile(path+".new", []byte("OTHER"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path+".new", past, past); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("inode before %d, after %d", before, inode(t, path))
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := FileOutput{Path: filepath.Join(t.TempDir(), "saved"), Replace: true}
			if err := os.WriteFile(o.Path, []byte("other"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(o.Path, past, past); err != nil {
				t.Fatal(err)
			}
			waitTick(t, o.Path)
			var theirs []byte
			_, err := o.Publish(func(stage string) error {
				change(t, o.Path)
				theirs, _ = os.ReadFile(o.Path)
				return writeSample(stage)
			}, verifySample)
			if !errors.Is(err, ErrOutputChanged) {
				t.Errorf("got %v, want a conflict", err)
			}
			if data, err := os.ReadFile(o.Path); err != nil || string(data) != string(theirs) {
				t.Errorf("the work of the other writer is lost: %q %v", data, err)
			}
		})
	}
}

// TestFileOutputIgnoresReaders proves that a program that only reads the old file causes no conflict.
func TestFileOutputIgnoresReaders(t *testing.T) {
	o := FileOutput{Path: filepath.Join(t.TempDir(), "saved"), Replace: true}
	if err := os.WriteFile(o.Path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitTick(t, o.Path)
	if _, err := o.Publish(func(stage string) error {
		if _, err := os.ReadFile(o.Path); err != nil {
			return err
		}
		return writeSample(stage)
	}, verifySample); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func inode(t *testing.T, path string) uint64 {
	t.Helper()
	return status(t, path).Sys().(*syscall.Stat_t).Ino
}
