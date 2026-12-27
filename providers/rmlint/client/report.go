package client

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

type row struct {
	Type, Path, Checksum string
	Size                 *int64
	Original             *bool `json:"is_original"`
	Twins                int
	Inode                json.Number
	Disk                 json.Number `json:"disk_id"`
}

// proven accepts a group without a checksum only for hard links: rmlint does not read them, because they are one file.
func (r row) proven(first row) bool {
	return r.Checksum != "" || (r.Inode != "" && r.Inode == first.Inode && r.Disk == first.Disk)
}

type Report struct {
	Rows      []row
	Originals int
	Paranoid  bool
}

func decode(src io.Reader, mode string) (Report, error) {
	var r Report
	var parts []json.RawMessage
	dec := json.NewDecoder(src)
	if dec.Decode(&parts) != nil || len(parts) < 2 || dec.Decode(new(any)) != io.EOF {
		return r, errReport
	}
	var header struct {
		Description string
		Algorithm   string `json:"checksum_type"`
	}
	var footer struct {
		Aborted    *bool
		Progress   int
		Duplicates *int
		Sets       *int `json:"duplicate_sets"`
	}
	if json.Unmarshal(parts[0], &header) != nil || header.Description != "rmlint json-dump of lint files" || header.Algorithm == "" {
		return r, errReport
	}
	if json.Unmarshal(parts[len(parts)-1], &footer) != nil || footer.Aborted == nil || *footer.Aborted || footer.Progress != 100 || footer.Duplicates == nil || footer.Sets == nil {
		return r, errReport
	}
	r.Paranoid = header.Algorithm == "paranoid"
	if mode == "compare" && !r.Paranoid {
		return r, errReport
	}
	copies, remaining := 0, 0
	var first row
	for _, part := range parts[1 : len(parts)-1] {
		var item row
		if json.Unmarshal(part, &item) != nil || item.Path == "" || item.Size == nil || *item.Size < 0 || item.Original == nil {
			return r, errReport
		}
		switch item.Type {
		case "part_of_directory":
			if mode != "duplicate-directories" || remaining != 0 {
				return r, errReport
			}
			continue
		case "emptydir":
			if mode != "empty-directories" || *item.Size != 0 {
				return r, errReport
			}
		case "emptyfile":
			if remaining != 0 || *item.Size != 0 || (mode != "empty" && mode != "replay") {
				return r, errReport
			}
		case "duplicate_dir", "duplicate_file":
			if (item.Type == "duplicate_dir") != (mode == "duplicate-directories") || mode == "empty-directories" {
				return r, errReport
			}
			if mode == "empty" || item.Twins < 2 {
				return r, errReport
			}
			if *item.Original {
				if remaining != 0 {
					return r, errReport
				}
				first = item
				remaining = item.Twins - 1
				r.Originals++
			} else {
				if remaining == 0 || item.Twins != first.Twins || item.Checksum != first.Checksum || *item.Size != *first.Size || !item.proven(first) {
					return r, errReport
				}
				remaining--
				copies++
			}
		default:
			return r, errReport
		}
		r.Rows = append(r.Rows, item)
	}
	// With merged directories rmlint counts file sets in the footer, even zero for a matching pair.
	if remaining != 0 || (mode != "duplicate-directories" && (copies != *footer.Duplicates || r.Originals != *footer.Sets)) {
		return r, errReport
	}
	return r, nil
}

// CSV has no footer. Compare each byte with the rows of the same scan's JSON stream.
// A CSV reader would change a carriage return in a name.
func (r Report) verifyCSV(src io.Reader) error {
	raw, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	var want strings.Builder
	want.WriteString("type,path,size,checksum\n")
	for _, v := range r.Rows {
		path := strings.ReplaceAll(v.Path, `"`, `""`)
		want.WriteString(v.Type + `,"` + path + `",` + strconv.FormatInt(*v.Size, 10) + "," + v.Checksum + "\n")
	}
	if replaceInvalid(string(raw)) != want.String() {
		return errReport
	}
	return nil
}

// replaceInvalid does what encoding/json did to the paths of the rows: each byte that is not UTF-8 becomes U+FFFD.
func replaceInvalid(s string) string {
	var b strings.Builder
	for _, c := range s {
		b.WriteRune(c)
	}
	return b.String()
}
