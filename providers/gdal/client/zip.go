package client

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

func zipFiles(s *session, t *task) error {
	args := append(strings.Fields(t.Verb), t.args...)
	for _, path := range t.inputs {
		args = append(args, "--input="+local(path))
	}
	var before []content
	optimize := t.Verb == "vsi sozip optimize"
	if optimize {
		// gdal takes any file here and adds it to a new archive, so the client first proves that the input is one.
		if _, err := s.gdal("vsi", "sozip", "validate", "--input="+local(t.inputs[0])); err != nil {
			return err
		}
		var err error
		if before, err = contents(t.inputs[0]); err != nil {
			return &DatasetError{"the archive has a damaged member: " + err.Error()}
		}
	}
	if _, err := s.gdal(append(args, "--output="+t.result)...); err != nil {
		return err
	}
	if optimize {
		if err := cutFirst(t.result, len(before)); err != nil {
			return err
		}
	}
	after, err := contents(t.result)
	if err != nil {
		return drift("a damaged archive")
	}
	if optimize && !slices.Equal(before, after) {
		return drift("the new archive has other members")
	}
	if _, err := s.gdal("vsi", "sozip", "validate", "--input="+t.result); err != nil {
		return err
	}
	entries, err := s.members(t.result)
	if err != nil {
		return err
	}
	if len(entries) != len(after) {
		return drift("another number of members")
	}
	t.facts = memberFacts(entries)
	return nil
}

// content is one member of an archive whose bytes agree with their CRC.
type content struct {
	name string
	crc  uint32
	size uint64
}

func contents(path string) ([]content, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = z.Close() }()
	var list []content
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		// The reader of Go compares the CRC at the end of the member.
		_, err = io.Copy(io.Discard, r)
		if err = errors.Join(err, r.Close()); err != nil {
			return nil, err
		}
		list = append(list, content{f.Name, f.CRC32, f.UncompressedSize64})
	}
	return list, nil
}

const (
	endSize   = 22
	entrySize = 46
)

// cutFirst removes the first member. gdal 3.13.4 puts the source archive itself there when it optimizes an archive (sources/gdal-runs.txt).
// The seek indexes count from their own member, so they stay right when the members move. A release without the defect has nothing to cut.
func cutFirst(path string, want int) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	le := binary.LittleEndian
	end := len(raw) - endSize
	if end < 0 || le.Uint32(raw[end:]) != 0x06054b50 {
		return drift("an archive with another end")
	}
	total, size, start := int(le.Uint16(raw[end+10:])), int(le.Uint32(raw[end+12:])), int(le.Uint32(raw[end+16:]))
	if total == want {
		return nil
	}
	if total != want+1 || want == 0 || start+size != end {
		return drift("an archive with another number of members")
	}
	entry := func(at int) (next, offset int, err error) {
		if at+entrySize > end || le.Uint32(raw[at:]) != 0x02014b50 {
			return 0, 0, drift("an archive with another directory")
		}
		return at + entrySize + int(le.Uint16(raw[at+28:])) + int(le.Uint16(raw[at+30:])) + int(le.Uint16(raw[at+32:])), int(le.Uint32(raw[at+42:])), nil
	}
	second, first, err := entry(start)
	if err != nil {
		return err
	}
	_, cut, err := entry(second)
	if err != nil {
		return err
	}
	if first != 0 || cut <= 0 || cut > start {
		return drift("an archive in another order")
	}
	for at := second; at < end; {
		next, offset, err := entry(at)
		if err != nil || offset < cut {
			return drift("an archive in another order")
		}
		le.PutUint32(raw[at+42:], uint32(offset-cut))
		at = next
	}
	le.PutUint16(raw[end+8:], uint16(want))
	le.PutUint16(raw[end+10:], uint16(want))
	le.PutUint32(raw[end+12:], uint32(end-second))
	le.PutUint32(raw[end+16:], uint32(start-cut))
	return os.WriteFile(path, slices.Concat(raw[cut:start], raw[second:]), 0o600)
}
