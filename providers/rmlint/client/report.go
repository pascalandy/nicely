package client

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strconv"
)

type row struct {
	Type, Path, Checksum string
	Size                 *int64
	Original             *bool `json:"is_original"`
	Twins                int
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
		case "emptyfile":
			if remaining != 0 || *item.Size != 0 || (mode != "empty" && mode != "replay") {
				return r, errReport
			}
		case "duplicate_file":
			if mode == "empty" || item.Checksum == "" || item.Twins < 2 {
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
				if remaining == 0 || item.Twins != first.Twins || item.Checksum != first.Checksum || *item.Size != *first.Size {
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
	if remaining != 0 || copies != *footer.Duplicates || r.Originals != *footer.Sets {
		return r, errReport
	}
	return r, nil
}

// CSV has no footer. Check every row against the same scan's JSON stream.
func (r Report) verifyCSV(src io.Reader) error {
	c := csv.NewReader(src)
	head, err := c.Read()
	if err != nil || !slices.Equal(head, []string{"type", "path", "size", "checksum"}) {
		return errReport
	}
	for _, v := range r.Rows {
		fields, e := c.Read()
		if e != nil || !slices.Equal(fields, []string{v.Type, v.Path, strconv.FormatInt(*v.Size, 10), v.Checksum}) {
			return errReport
		}
	}
	if _, err = c.Read(); err != io.EOF {
		return errReport
	}
	return nil
}
