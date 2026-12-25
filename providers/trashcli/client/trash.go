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

// checkMount refuses an item that is or holds a mount point. A move empties the first one.
// The second one moves with its mount, and a later trash-empty deletes the mounted files.
// It also refuses a folder whose trash is on another mount. trash-put copies such a folder,
// then removes the source, and can stop halfway.
func checkMount(folder bool, item, trash string, points []string) error {
	for _, point := range points {
		if within(point, item) {
			return errProtected
		}
	}
	if folder && mountOf(item, points) != mountOf(trash, points) {
		return errNoTrash
	}
	return nil
}

// within reports whether the path is the folder or lies in it.
func within(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/")
}

// mountOf returns the mount point that is closest above the path.
func mountOf(path string, points []string) string {
	found := ""
	for _, point := range points {
		if within(path, point) && len(point) > len(found) {
			found = point
		}
	}
	return found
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
	return err == nil && within(operand, home)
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
	uid, place := strconv.Itoa(os.Getuid()), top
	folders := []string{filepath.Join(top, ".Trash-"+uid)}
	// trash-put uses a shared trash folder only when it is sticky and no link.
	if info, err := os.Lstat(filepath.Join(top, ".Trash")); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		folders = append(folders, filepath.Join(top, ".Trash", uid))
	}
	if top == homeTop {
		folders, place = []string{home}, near
	} else if homeFallback {
		folders = append(folders, home)
	}
	points, err := mountPoints()
	if err != nil {
		return err
	}
	if err := checkMount(t.Info.IsDir(), t.Operand, place, points); err != nil {
		return err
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
