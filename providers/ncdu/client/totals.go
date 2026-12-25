package client

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

// Totals sums up one JSON export, in the format of sources/ncdu-jsonfmt.txt.
type Totals struct {
	// Root is the absolute path of the scanned folder.
	Root string
	// Files counts each entry that is not a folder. Folders counts the root too.
	Files, Folders int64
	// DiskBytes is the space in use, with folders. FileBytes is the length of
	// the files alone. Both count a hard linked file once.
	DiskBytes, FileBytes int64
	// Excluded counts the entries that a pattern left out, and
	// OtherFilesystems the folders of another filesystem.
	Excluded, OtherFilesystems int64
	// ReadErrors counts the entries that ncdu could not read.
	ReadErrors int64
	// NonUTF8 counts the names that hold bytes that are not UTF-8.
	NonUTF8 int64
	// Extended says that the export holds owners, modes, and dates.
	Extended bool
}

type entry struct {
	name         string
	asize, dsize int64
	dev          *uint64
	ino, links   uint64
	excluded     string
	readError    bool
	// linked marks a hard link in an export of ncdu before 1.16, which has no nlink.
	linked         bool
	hasName, owned bool
}

type inode struct{ dev, ino uint64 }

var errFormat = errors.New("not an ncdu JSON export")

type reader struct {
	*json.Decoder
	totals Totals
	seen   map[inode]bool
	// devs holds the device of each open folder.
	devs []uint64
}

// readTotals reads a whole export. It keeps no tree. The
// decoder refuses more than 10,000 nested folders.
func readTotals(r io.Reader) (Totals, error) {
	d := reader{Decoder: json.NewDecoder(r), seen: map[inode]bool{}}
	var major, minor int
	var metadata map[string]json.RawMessage
	if d.next() != json.Delim('[') || d.Decode(&major) != nil || d.Decode(&minor) != nil ||
		d.Decode(&metadata) != nil || major != 1 || metadata == nil || d.next() != json.Delim('[') {
		return Totals{}, errFormat
	}
	if err := d.open(); err != nil {
		return Totals{}, err
	}
	for len(d.devs) > 0 {
		var err error
		switch d.next() {
		case json.Delim('['):
			err = d.open()
		case json.Delim('{'):
			var e entry
			if e, err = d.entry(); err == nil {
				d.add(e, false)
			}
		case json.Delim(']'):
			d.devs = d.devs[:len(d.devs)-1]
		default:
			err = errFormat
		}
		if err != nil {
			return Totals{}, err
		}
	}
	if d.next() != json.Delim(']') {
		return Totals{}, errFormat
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return Totals{}, errFormat
	}
	return d.totals, nil
}

// next returns nil at the end and for a syntax error, which no caller accepts.
func (d *reader) next() json.Token {
	token, err := d.Token()
	if err != nil {
		return nil
	}
	return token
}

// open reads the entry that starts a folder.
func (d *reader) open() error {
	if d.next() != json.Delim('{') {
		return errFormat
	}
	e, err := d.entry()
	if err != nil {
		return err
	}
	if len(d.devs) == 0 {
		d.totals.Root = e.name
	}
	d.devs = append(d.devs, d.add(e, true))
	return nil
}

func (d *reader) entry() (entry, error) {
	var e entry
	for d.More() {
		var target any = &json.RawMessage{}
		switch key := d.next(); key {
		case "name":
			target, e.hasName = &e.name, true
		case "asize":
			target = &e.asize
		case "dsize":
			target = &e.dsize
		case "dev":
			target = &e.dev
		case "ino":
			target = &e.ino
		case "nlink":
			target = &e.links
		case "hlnkc":
			target = &e.linked
		case "excluded":
			target = &e.excluded
		case "read_error":
			target = &e.readError
		case "uid", "gid", "mode", "mtime":
			e.owned = true
		case nil:
			return e, errFormat
		}
		if d.Decode(target) != nil {
			return e, errFormat
		}
	}
	if d.next() != json.Delim('}') || !e.hasName || e.name == "" || e.asize < 0 || e.dsize < 0 {
		return e, errFormat
	}
	return e, nil
}

// add counts one entry and returns its device.
func (d *reader) add(e entry, folder bool) uint64 {
	var dev uint64
	if len(d.devs) > 0 {
		dev = d.devs[len(d.devs)-1]
	}
	if e.dev != nil {
		dev = *e.dev
	}
	t := &d.totals
	t.Extended = t.Extended || e.owned
	if e.readError {
		t.ReadErrors++
	}
	if strings.ContainsRune(e.name, utf8.RuneError) {
		t.NonUTF8++
	}
	switch e.excluded {
	case "":
	case "otherfs", "othfs":
		t.OtherFilesystems++
		return dev
	default:
		t.Excluded++
		return dev
	}
	if folder {
		t.Folders++
		t.DiskBytes = sum(t.DiskBytes, e.dsize)
		return dev
	}
	t.Files++
	if e.links > 1 || e.linked {
		id := inode{dev, e.ino}
		if d.seen[id] {
			return dev
		}
		d.seen[id] = true
	}
	t.DiskBytes, t.FileBytes = sum(t.DiskBytes, e.dsize), sum(t.FileBytes, e.asize)
	return dev
}

// sum stops at the largest size, as ncdu does.
func sum(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
