package client

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// The first line of each private script. A dot-command that ends turns safe mode on again for the rest.
const (
	// rebuild loads a dump into a new database. A dump of a virtual table writes sqlite_schema, which the defensive mode refuses.
	rebuild = ".dbconfig defensive off\n"
	// guarded runs the script of the caller on a database with content. sqlite3 has this mode by default, and it keeps SQL from
	// damaging the file. The script holds no dot-command, so nothing turns the mode off.
	guarded      = ".dbconfig defensive on\n"
	scriptOffset = 1
)

// saveScript puts a script after its first line in a private file.
func saveScript(dir string, r io.Reader, head string) (string, error) {
	path := filepath.Join(dir, scriptName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	to := io.Writer(f)
	if head == guarded {
		to = io.MultiWriter(new(guard), f)
	}
	if _, err = f.WriteString(head); err == nil {
		_, err = io.Copy(to, r)
	}
	return path, errors.Join(err, f.Close())
}

func saveScriptFile(dir, from, head string) (string, error) {
	f, err := os.Open(from)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return saveScript(dir, bufio.NewReader(f), head)
}

// readScript runs a private script in safe mode. The empty transaction fails when the script leaves its own one open.
func readScript(script string) []step {
	return []step{user(""), dot(".read", script), own("BEGIN"), own("COMMIT")}
}
