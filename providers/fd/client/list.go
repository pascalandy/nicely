package client

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is the metadata of one match, which fd -l leaves to the text of ls -l.
type Entry struct {
	Path      string `json:"path"`
	Type      string `json:"type"`
	SizeBytes int64  `json:"size_bytes"`
	Mode      string `json:"mode"`
	Modified  string `json:"modified"`
	Target    string `json:"target,omitempty"`
}

// List searches, then reads the metadata of each match without following a link.
func (c Client) List(ctx context.Context, call provider.Call, q Query, limit int) ([]Entry, Found, error) {
	found, err := c.Search(ctx, call, q, limit)
	if err != nil {
		return nil, Found{}, err
	}
	entries := make([]Entry, 0, len(found.Values))
	for _, value := range found.Values {
		entry, err := describe(entryPath(value))
		if err != nil {
			// The entry changed after the search.
			found.SearchErrors++
			if len(found.ErrorSamples) < maxSamples {
				found.ErrorSamples = append(found.ErrorSamples, err.Error())
			}
			continue
		}
		entries = append(entries, entry)
	}
	return entries, found, nil
}

// entryPath drops the "/" that fd adds after a folder.
func entryPath(value string) string { return strings.TrimSuffix(value, "/") }

func describe(path string) (Entry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Entry{}, err
	}
	entry := Entry{
		Path: path, Type: typeName(info.Mode()), SizeBytes: info.Size(),
		Mode: info.Mode().String(), Modified: info.ModTime().UTC().Format(time.RFC3339),
	}
	if entry.Type == "symlink" {
		target, err := os.Readlink(path)
		if err != nil {
			return Entry{}, err
		}
		entry.Target = strings.ToValidUTF8(target, "\uFFFD")
	}
	return entry, nil
}

func typeName(mode fs.FileMode) string {
	switch {
	case mode.IsRegular():
		return "file"
	case mode.IsDir():
		return "directory"
	case mode&fs.ModeSymlink != 0:
		return "symlink"
	case mode&fs.ModeSocket != 0:
		return "socket"
	case mode&fs.ModeNamedPipe != 0:
		return "pipe"
	case mode&fs.ModeCharDevice != 0:
		return "char-device"
	case mode&fs.ModeDevice != 0:
		return "block-device"
	}
	return "other"
}
