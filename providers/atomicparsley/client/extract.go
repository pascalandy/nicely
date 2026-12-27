package client

import (
	"archive/zip"
	"bytes"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

func (m movie) extract(c provider.Call, op string) ([]byte, error) {
	if op == "dump" {
		if m.udta.Size == 0 || m.udta.Size > 128<<20 {
			return nil, ErrInvalid
		}
		f, e := os.Open(c.Args[0])
		if e != nil {
			return nil, e
		}
		defer func() { _ = f.Close() }()
		return io.ReadAll(io.NewSectionReader(f, m.udta.Offset, m.udta.Size))
	}
	files := map[string][]byte{}
	for _, k := range slices.Sorted(maps.Keys(m.tags)) {
		for _, v := range m.tags[k] {
			switch op {
			case "extract-art":
				if k == ilst+"covr" && len(v) > 8 {
					return []byte(v[8:]), nil
				}
			case "extract-picture":
				if strings.HasSuffix(k, ":APIC") && len(picture(v)) > 0 {
					return picture(v), nil
				}
			case "extract-file", "extract-files":
				name, ok := strings.CutPrefix(k, uuid)
				if !ok || !validName(name) || op == "extract-file" && c.Flags["name"] != name {
					continue
				}
				if data := attachment(v); data != nil {
					if _, dup := files[name]; dup {
						return nil, ErrInvalid
					}
					files[name] = data
				}
			}
		}
	}
	if len(files) == 0 {
		return nil, ErrInvalid
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if len(files) == 1 {
			return files[name], nil
		}
		entry, err := w.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = entry.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
