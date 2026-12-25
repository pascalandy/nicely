package client

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

type mount struct {
	id   uint64
	root bool
}

// checkMount refuses a move that is no rename. trash-put then copies the item and removes the source,
// which empties a mount point and can leave a folder half removed.
func checkMount(folder bool, item, trash mount) error {
	switch {
	case item.root:
		return errProtected
	case folder && item.id != trash.id:
		return errNoTrash
	}
	return nil
}

var (
	errProtected = errors.New("protected path")
	errNoTrash   = errors.New("the trash is on another mount")
)

// blockedError names a trash folder that refuses new files. trash-put would retry without end.
type blockedError struct{ path string }

func (e *blockedError) Error() string { return "blocked trash: " + e.path }

var trashName = regexp.MustCompile(`^\.Trash(-[0-9]+)?$`)

// inTrash reports whether the path is a trash folder or lies in one.
func inTrash(operand string) bool {
	for _, part := range strings.Split(operand, "/") {
		if trashName.MatchString(part) {
			return true
		}
	}
	data, err := dataHome()
	if err != nil {
		return false
	}
	home, err := filepath.EvalSymlinks(filepath.Join(data, "Trash"))
	return err == nil && (operand == home || strings.HasPrefix(operand, home+"/"))
}

// checkTrash looks at the trash that trash-put selects for an item in parent.
// On the volume of the home trash, that is the home trash. Elsewhere, it is at the top of the volume.
func (t Target) checkTrash(parent string, homeFallback bool) error {
	data, err := dataHome()
	if err != nil {
		return err
	}
	home := filepath.Join(data, "Trash")
	near := existing(home)
	top, homeTop := volumeOf(parent), volumeOf(near)
	trash, shown := filepath.Join(top, ".Trash-"+strconv.Itoa(os.Getuid())), top
	if top == homeTop {
		trash, shown = home, near
	}
	item, err := mountOf(t.Operand)
	if err != nil {
		return err
	}
	place, err := mountOf(shown)
	if err != nil {
		return err
	}
	if err := checkMount(t.Info.IsDir(), item, place); err != nil {
		return err
	}
	folders := []string{trash}
	if homeFallback {
		folders = append(folders, home)
	}
	for _, folder := range folders {
		for _, path := range []string{folder, filepath.Join(folder, "info"), filepath.Join(folder, "files")} {
			if info, err := os.Stat(path); err == nil && info.IsDir() && syscall.Access(path, writeSearch) != nil {
				return &blockedError{path: path}
			}
		}
	}
	return nil
}

// existing returns the path without links, or its closest parent that exists.
func existing(path string) string {
	for {
		if real, err := filepath.EvalSymlinks(path); err == nil || path == filepath.Dir(path) {
			return real
		}
		path = filepath.Dir(path)
	}
}

// volumeOf goes up to the last folder of the same device, as trash-put does.
func volumeOf(path string) string {
	for up := filepath.Dir(path); up != path; up = filepath.Dir(path) {
		a, errA := os.Lstat(path)
		b, errB := os.Lstat(up)
		if errA != nil || errB != nil || a.Sys().(*syscall.Stat_t).Dev != b.Sys().(*syscall.Stat_t).Dev {
			break
		}
		path = up
	}
	return path
}
