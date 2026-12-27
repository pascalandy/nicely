package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Reopen the actual artifact. Presentation formats have no local table
// loader, so compare every line from the text loader with the verified
// rendering of the source. Never accept a partial reload.
func (r Request) readBack(ctx context.Context, call provider.Call, manifest []byte, dir string, data []byte) error {
	path := filepath.Join(dir, "result."+r.Format)
	format := r.Format
	// Binary artifacts were reopened by their native readers in verify.
	if binaryFormat(format) {
		return nil
	}
	if format == "tsv" {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
	}
	switch format {
	case "html", "jira", "md":
		format = "txt"
	}
	rows, err := loadRows(ctx, call, manifest, path, format)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			return ErrFormat
		}
		return err
	}
	if format == "txt" {
		if len(rows) < 2 {
			return ErrFormat
		}
		lines := make([]string, 0, len(rows)-1)
		for _, row := range rows[1:] {
			if len(row) != 1 {
				return ErrFormat
			}
			lines = append(lines, row[0])
		}
		if !displayMatches(r.Format, lines, r.Rows) {
			return ErrFormat
		}
		return nil
	}
	if format == "lsv" && len(rows) == len(r.Rows)+1 && strings.Join(rows[len(rows)-1], "") == "" {
		rows = rows[:len(rows)-1]
	}
	if !sameRows(r.Rows, rows) {
		return ErrFormat
	}
	return nil
}
