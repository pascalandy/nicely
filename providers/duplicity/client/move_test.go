package client

import (
	"os"
	"path/filepath"
)

// Fault-injection tests use the same exclusive primitive as production.
func publishDir(from, to string) error {
	a, err := os.Open(filepath.Dir(from))
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()
	b, err := os.Open(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer func() { _ = b.Close() }()
	return moveExclusive(a, filepath.Base(from), b, filepath.Base(to))
}
