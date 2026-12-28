package platform

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// noHardLinks reports a filesystem without hard links. vfat and FUSE without a link operation report EPERM.
// Exclusive creation still checks directory permissions.
func noHardLinks(err error) bool {
	return errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS)
}

// moveReserved is for filesystems without exclusive rename or hard links.
// Unlike the check followed by rename in COR-104-T7, O_EXCL claims the name
// atomically. Only our unchanged, empty reservation may be replaced or removed.
func (m stageMoves) moveReserved(from, to string) error {
	create, discard := m.create, m.discard
	if create == nil {
		create = os.OpenFile
	}
	if discard == nil {
		discard = os.Remove
	}
	file, err := create(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	before, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil {
		return errors.Join(statErr, closeErr)
	}
	if checkErr := m.checkReservation(to, before); checkErr != nil {
		return errors.Join(checkErr, closeErr)
	}
	err = closeErr
	if err == nil {
		replace := m.replace
		if replace == nil {
			replace = os.Rename
		}
		err = replace(from, to)
	}
	if err != nil {
		if checkErr := m.checkReservation(to, before); checkErr != nil {
			return errors.Join(err, checkErr)
		}
		err = errors.Join(err, discard(to))
	}
	return err
}

func (m stageMoves) checkReservation(path string, before fs.FileInfo) error {
	lstat := m.lstat
	if lstat == nil {
		lstat = os.Lstat
	}
	now, err := lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrOutputChanged // another program removed it
	}
	if err != nil {
		return &os.PathError{Op: "inspect reservation left at", Path: path, Err: err}
	}
	// The exclusive create made a regular file, but it could already have been
	// written before Stat. Unchanged checks the current size as well as identity.
	if before.Size() != 0 || !Unchanged(before, now) {
		return ErrOutputChanged
	}
	return nil
}
