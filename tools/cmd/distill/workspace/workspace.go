// Package workspace isolates the build and the disposable target of one provider attempt.
package workspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

type owner struct {
	Dir, ID, Nonce     string
	Root, Target, Core uint64
}

type Workspace struct{ saved owner }

func (w *Workspace) Dir() string    { return w.saved.Dir }
func (w *Workspace) Target() string { return filepath.Join(w.Dir(), "target") }

const marker = ".owner.json"

var folders = []string{"bin", "core", "target", "tmp", "home", "config", "data", "state", "cache"}

func inode(dir string) (uint64, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("expected an owned directory at %s", dir)
	}
	return info.Sys().(*syscall.Stat_t).Ino, nil
}

func Create(parent, id string) (*Workspace, error) {
	if !filepath.IsAbs(parent) || !records.IsID(id) {
		return nil, fmt.Errorf("invalid workspace parent or attempt ID")
	}
	base, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, err
	}
	// A parent cleanup removes its entire tree, including workspaces nested below its target.
	for dir := base; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, marker)); !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("workspace parent is owned or cannot be verified at %s", dir)
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	dir := filepath.Join(base, id)
	if strings.ContainsRune(dir, os.PathListSeparator) {
		return nil, fmt.Errorf("ambiguous PATH entry %s", dir)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	w := &Workspace{saved: owner{Dir: dir, ID: id, Nonce: rand.Text()}}
	for _, name := range folders {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			return nil, err
		}
	}
	w.saved.Root, err = inode(dir)
	if err != nil {
		return nil, err
	}
	w.saved.Target, err = inode(w.Target())
	if err != nil {
		return nil, err
	}
	w.saved.Core, err = inode(filepath.Join(dir, "core"))
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(w.saved)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, marker), b, 0o600); err != nil {
		return nil, err
	}
	return w, nil
}

func Open(dir, id string) (*Workspace, error) {
	w, err := load(dir, id)
	if err != nil {
		return nil, err
	}
	if err := w.checkFolders(false); err != nil {
		return nil, err
	}
	return w, nil
}

// ResumeCleanup allows missing children only when the attempt still owns the directory.
func ResumeCleanup(dir, id string) error {
	w, err := load(dir, id)
	if err != nil {
		return err
	}
	return w.Cleanup()
}

func load(dir, id string) (*Workspace, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	if real != dir || !filepath.IsAbs(dir) || !records.IsID(id) || filepath.Base(dir) != id {
		return nil, fmt.Errorf("invalid attempt path %s", dir)
	}
	var w Workspace
	if err := readRecord(filepath.Join(dir, marker), &w.saved); err != nil {
		return nil, err
	}
	root, err := inode(dir)
	if err != nil || w.saved.Dir != dir || w.saved.ID != id || w.saved.Nonce == "" || w.saved.Root != root {
		return nil, fmt.Errorf("workspace ownership mismatch at %s", dir)
	}
	return &w, nil
}

func readRecord(path string, dst any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid record at %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func (w *Workspace) check(cleaning bool) error {
	current, err := load(w.Dir(), w.saved.ID)
	if err != nil {
		return err
	}
	if current.saved != w.saved {
		return fmt.Errorf("workspace replaced at %s", w.Dir())
	}
	return w.checkFolders(cleaning)
}

func (w *Workspace) checkFolders(cleaning bool) error {
	for _, name := range folders {
		p := filepath.Join(w.Dir(), name)
		got, err := inode(p)
		if cleaning && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if name == "target" && got != w.saved.Target || name == "core" && got != w.saved.Core {
			return fmt.Errorf("owned directory replaced at %s", p)
		}
	}
	return nil
}

func (w *Workspace) Environment() []string {
	dir := w.Dir()
	core := filepath.Join(dir, "core")
	return []string{
		"PATH=" + filepath.Join(dir, "bin") + string(os.PathListSeparator) + core, "HOME=" + filepath.Join(dir, "home"), "TMPDIR=" + filepath.Join(dir, "tmp"),
		"XDG_BIN_HOME=" + core, "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
		"XDG_DATA_HOME=" + filepath.Join(dir, "data"), "XDG_STATE_HOME=" + filepath.Join(dir, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "DBUS_SESSION_BUS_ADDRESS=disabled:",
		"GOFLAGS= ", "GOWORK=off", "GOENV=off", "GOTOOLCHAIN=local", "GOPROXY=off", "CGO_ENABLED=0",
	}
}

func (w *Workspace) Cleanup() error {
	if _, err := os.Lstat(w.Dir()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := w.check(true); err != nil {
		return err
	}
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	// Keep the owner until the last child is gone so a restart can retry partial removal.
	for _, entry := range entries {
		if entry.Name() != marker {
			if err := root.RemoveAll(entry.Name()); err != nil {
				return err
			}
		}
	}
	if err := root.Remove(marker); err != nil {
		return err
	}
	return os.Remove(w.Dir())
}
