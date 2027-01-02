package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

// Target is the checked item that a call moves.
type Target struct {
	// Operand is the absolute path that trash-put gets. Its parent holds no link and no "..".
	Operand string
	Info    fs.FileInfo
}

// Kind names what the item is, without following a link.
func (t Target) Kind() string {
	switch mode := t.Info.Mode(); {
	case mode.IsRegular():
		return "file"
	case mode.IsDir():
		return "folder"
	case mode&fs.ModeSymlink != 0:
		return "link"
	default:
		return "other"
	}
}

// inspect refuses each path whose move could fail. After a failed rename, trash-put copies
// the item and then removes the source, so a late refusal can lose the content of a folder.
func inspect(path string, homeFallback bool) (Target, error) {
	if path == "" || !utf8.ValidString(path) {
		return Target{}, &UsageError{Hint: "path", Path: path}
	}
	name := strings.TrimRight(path, "/")
	if name == "" {
		return Target{}, &PathError{Code: CodeProtectedPath, Path: path}
	}
	// filepath.Split keeps the text of the parent. Dir and Join would remove a ".." that follows a link.
	parent, base := filepath.Split(name)
	if base == "." || base == ".." {
		return Target{}, &UsageError{Hint: "path", Path: path}
	}
	if parent == "" {
		parent = "."
	}
	rawParent := parent
	if !filepath.IsAbs(parent) {
		wd, err := os.Getwd()
		if err != nil {
			return Target{}, &RuntimeError{Err: err}
		}
		// PWD may contain a link. Resolve it before interpreting any ".." in parent.
		parent = wd + string(filepath.Separator) + parent
	}
	parent, err := checkedDirectory(rawParent, parent)
	if errors.Is(err, errProtected) {
		return Target{}, &PathError{Code: CodeProtectedPath, Path: path}
	}
	if err != nil {
		return Target{}, pathProblem(path, err)
	}
	target := Target{Operand: filepath.Join(parent, base)}
	if target.Info, err = os.Lstat(target.Operand); err != nil {
		return Target{}, pathProblem(path, err)
	}
	if name != path {
		// A slash at the end asks for a folder. A link to a folder still moves as the link.
		if info, err := os.Stat(target.Operand); err != nil || !info.IsDir() {
			return Target{}, &UsageError{Hint: "path", Path: path}
		}
	}
	err = target.movable(parent)
	if err == nil {
		err = target.checkTrash(parent, homeFallback)
	}
	var blocked *blockedError
	switch {
	case err == nil:
		return target, nil
	case errors.Is(err, errProtected):
		return Target{}, &PathError{Code: CodeProtectedPath, Path: path}
	case errors.Is(err, errNoTrash):
		return Target{}, &PathError{Code: CodeNoTrashFolder, Path: path}
	case errors.As(err, &blocked):
		return Target{}, &PathError{Code: CodePermissionDenied, Path: blocked.path}
	default:
		return Target{}, &PathError{Code: CodePermissionDenied, Path: path}
	}
}

// A bind mount can give PWD the same inode as "." but a different parent.
// Compare the directory the kernel traverses with the one trash-put would use.
func checkedDirectory(raw, candidate string) (string, error) {
	want, err := os.Stat(raw)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	got, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !os.SameFile(want, got) {
		return "", errProtected
	}
	return resolved, nil
}

func pathProblem(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return &PathError{Code: CodeFileNotFound, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{Code: CodePermissionDenied, Path: path}
	default:
		return &RuntimeError{Err: err}
	}
}

// The write and search bits of access(2).
const writeSearch = 0x2 | 0x1

func (t Target) movable(parent string) error {
	if inTrash(t.Operand) || t.holdsProtected() {
		return errProtected
	}
	folder, err := os.Stat(parent)
	if err != nil {
		return err
	}
	item, ok := t.Info.Sys().(*syscall.Stat_t)
	around, okParent := folder.Sys().(*syscall.Stat_t)
	if !ok || !okParent {
		return errors.New("no owner information")
	}
	if t.Info.IsDir() {
		if item.Dev != around.Dev {
			return errProtected
		}
		// Moving a folder rewrites its "..", which needs access to the folder itself.
		if err := syscall.Access(t.Operand, writeSearch); err != nil {
			return err
		}
	}
	if err := syscall.Access(parent, writeSearch); err != nil {
		return err
	}
	uid := os.Geteuid()
	if folder.Mode()&fs.ModeSticky != 0 && uid != 0 && int(item.Uid) != uid && int(around.Uid) != uid {
		return fs.ErrPermission
	}
	return nil
}

// holdsProtected reports whether the item is or holds the home folder or the home trash.
// A link on the way to one of them counts too, because its move cuts the way.
func (t Target) holdsProtected() bool {
	var kept []string
	if home, err := os.UserHomeDir(); err == nil {
		kept = append(kept, home)
	}
	if data, err := dataHome(); err == nil {
		kept = append(kept, filepath.Join(data, "Trash"))
	}
	for _, path := range kept {
		for _, way := range []string{path, existing(path)} {
			for ; ; way = filepath.Dir(way) {
				link, errLink := os.Lstat(way)
				folder, errFolder := os.Stat(way)
				if errLink == nil && os.SameFile(link, t.Info) || errFolder == nil && os.SameFile(folder, t.Info) {
					return true
				}
				if way == filepath.Dir(way) {
					break
				}
			}
		}
	}
	return false
}

// dataHome follows the XDG rule: an unset, empty, or relative value means the default.
// trash-put itself reads an empty value as the root folder.
func dataHome() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(home) {
			return "", errors.New("the home folder is not absolute")
		}
		data = home + "/.local/share"
	}
	clean := filepath.Clean(data)
	if strings.Contains(data+"/", "/../") {
		if _, err := checkedDirectory(data, clean); err != nil {
			return "", errProtected
		}
	}
	return clean, nil
}
