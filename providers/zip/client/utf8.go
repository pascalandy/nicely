package client

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const utf8Flag = 1 << 11

func (j Job) hasUTF8Names() bool {
	for name, f := range j.members {
		if f.Flags&utf8Flag != 0 && len(name) != utf8.RuneCountInString(name) {
			return true
		}
	}
	return false
}

// Zip 3.0 clears the UTF-8 flag even on retained entries with -UN=N.
// Copy compressed data verbatim and mark non-ASCII names in both headers.
func restoreUTF8(stage string) error {
	z, err := zip.OpenReader(stage)
	if err != nil {
		return err
	}
	defer func() { _ = z.Close() }()
	if err = validate(stage, z); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(stage), "utf8-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(out.Name()) }()
	w := zip.NewWriter(out)
	err = w.SetComment(z.Comment)
	for _, f := range z.File {
		if err != nil {
			break
		}
		if len(f.Name) != utf8.RuneCountInString(f.Name) {
			f.Flags |= utf8Flag
		}
		err = w.Copy(f)
	}
	if err = errors.Join(err, w.Close(), out.Close()); err != nil {
		return err
	}
	// stagedreplace: The rewritten archive replaces the private stage before verification.
	return os.Rename(out.Name(), stage)
}
