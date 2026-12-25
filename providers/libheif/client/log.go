package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// stem names the files in the private folder. heif-dec adds a number, a tile position, or a type to it.
const stem = "image"

var errLog = errors.New("the log of heif-dec does not match its files")

// lineLimit is longer than any line that names a file.
const lineLimit = 8192

// logReader keeps the names of the lines that announce a written file, as sources/heif-dec-runs.txt shows them.
type logReader struct {
	dir               string
	images, auxiliary []string
	line              []byte
}

func (r *logReader) Write(data []byte) (int, error) {
	for _, b := range data {
		if b == '\n' || b == '\r' {
			r.take(string(r.line))
			r.line = r.line[:0]
		} else if len(r.line) < lineLimit {
			r.line = append(r.line, b)
		}
	}
	return len(data), nil
}

func (r *logReader) take(line string) {
	for _, row := range []struct {
		start string
		to    *[]string
	}{
		{"Written to ", &r.images},
		{"Depth image written to ", &r.auxiliary},
		{"Auxiliary image written to ", &r.auxiliary},
	} {
		if name, found := strings.CutPrefix(line, row.start+r.dir+"/"); found {
			*row.to = append(*row.to, name)
		}
	}
}

// names gives the files of the job. Any file that the log does not name, or names twice, is an error.
func (r *logReader) names(dir, verb string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	logged := append(slices.Clone(r.images), r.auxiliary...)
	if len(r.images) == 0 {
		return nil, errLog
	}
	var parts []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case slices.Contains(logged, name):
		case verb == "item" && name == itemFile, filepath.Ext(name) == "."+verb && (verb == "exif" || verb == "xmp"):
			parts = append(parts, name)
		default:
			return nil, errLog
		}
	}
	if len(entries) != len(logged)+len(parts) {
		return nil, errLog
	}
	switch verb {
	case "auxiliary":
		return r.auxiliary, nil
	case "exif", "xmp", "item":
		// Two images give image-1 and image-2, and image-10 follows image-9.
		slices.SortFunc(parts, func(a, b string) int {
			if len(a) != len(b) {
				return len(a) - len(b)
			}
			return strings.Compare(a, b)
		})
		return parts, nil
	}
	return r.images, nil
}

// destination puts the addition of heif-dec between the stem and the extension of the output.
func destination(output, name string) string {
	if name == itemFile {
		return output
	}
	added := strings.TrimPrefix(strings.TrimSuffix(name, filepath.Ext(name)), stem)
	ext := filepath.Ext(output)
	return strings.TrimSuffix(output, ext) + added + ext
}
