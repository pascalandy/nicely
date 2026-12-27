package platform

import (
	"errors"
	"io/fs"
	"os"
)

// moveReserved is for filesystems without exclusive rename or hard links.
// Unlike the check followed by rename in COR-104-T7, O_EXCL claims the name
// atomically. Only our unchanged, empty reservation may be replaced or removed.
func (m stageMoves) moveReserved(from, to string) error {
	file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	before, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil {
		return errors.Join(statErr, closeErr)
	}
	if !reservationUnchanged(to, before) {
		return ErrOutputChanged
	}
	err = closeErr
	if err == nil {
		replace := m.replace
		if replace == nil {
			replace = os.Rename
		}
		err = replace(from, to)
	}
	if err != nil && reservationUnchanged(to, before) {
		err = errors.Join(err, os.Remove(to))
	}
	return err
}

func reservationUnchanged(path string, before fs.FileInfo) bool {
	// On exFAT, empty files may share an inode number and timestamps can be coarse.
	now, err := os.Lstat(path)
	return err == nil && before.Mode().IsRegular() && before.Size() == 0 && now.Size() == 0 && Unchanged(before, now)
}
