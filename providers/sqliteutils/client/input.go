package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

func recordCount(data []byte, kind string, fields map[string]string) int {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return 0
	}
	if kind == "csv" || kind == "tsv" {
		r := csv.NewReader(bytes.NewReader(data))
		if kind == "tsv" {
			r.Comma = '\t'
		}
		names, err := r.Read()
		if err != nil {
			return 0
		}
		seen := map[string]bool{}
		for _, key := range names {
			if !validName(key) || seen[fold(key)] {
				return 0
			}
			seen[fold(key)] = true
			if fields != nil {
				fields[fold(key)] = key
			}
		}
		for n := 0; ; n++ {
			_, err = r.Read()
			if err != nil {
				if err == io.EOF {
					return n
				}
				return 0
			}
		}
	}
	if kind == "nl" {
		lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
		for _, line := range lines {
			if !object(line, fields) {
				return 0
			}
		}
		return len(lines)
	}
	if kind == "json" && bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		if object(data, fields) {
			return 1
		}
		return 0
	}
	var rows []json.RawMessage
	if kind != "json" || json.Unmarshal(data, &rows) != nil || len(rows) == 0 {
		return 0
	}
	for _, row := range rows {
		if !object(row, fields) {
			return 0
		}
	}
	return len(rows)
}

func object(data []byte, fields map[string]string) bool {
	if !json.Valid(data) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if t, _ := dec.Token(); t != json.Delim('{') {
		return false
	}
	return values(dec, '{', true, fields)
}

// The outer keys become SQLite identifiers. Nested keys remain JSON.
func values(dec *json.Decoder, start json.Delim, root bool, fields map[string]string) bool {
	seen := map[string]bool{}
	for dec.More() {
		if start == '{' {
			token, _ := dec.Token()
			key, _ := token.(string)
			k := key
			if root {
				if !validName(key) {
					return false
				}
				k = fold(key)
				if fields != nil {
					fields[k] = key
				}
			}
			if seen[k] || strings.ContainsRune(k, 0) {
				return false
			}
			seen[k] = true
		}
		value, err := dec.Token()
		if err != nil {
			return false
		}
		switch v := value.(type) {
		case json.Delim:
			if !values(dec, v, false, nil) {
				return false
			}
		case string:
			if strings.ContainsRune(v, 0) {
				return false
			}
		case json.Number:
			if root {
				if _, err := v.Int64(); err != nil {
					if _, err := v.Float64(); err != nil || !strings.ContainsAny(v.String(), ".Ee") {
						return false
					}
				}
			}
		}
	}
	_, err := dec.Token()
	return err == nil && (!root || len(seen) > 0)
}

// Snapshot each validated record source under a safe name. Memory uses
// the generated t1, t2 aliases, independent of caller path syntax.
func (s *session) files(dir, raw string) ([]string, error) {
	paths := []string{raw}
	if s.job == "memory" {
		paths = append(paths, s.call.Lists["file"]...)
	}
	if s.job == "insert-files" {
		paths = s.call.Args[2:]
	}
	var names []string
	for n, path := range paths {
		s.result.Detail = path
		if platform.CheckRegularInput(path) != nil || s.job != "memory" && platform.CheckDistinctPaths(path, s.call.Args[0]) != nil {
			return nil, input
		}
		if s.job == "insert-files" {
			names = append(names, platform.FileArg(path))
			continue
		}
		kind := "json"
		if s.job == "memory" || s.job == "save" {
			kind = strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
		}
		if s.job == "insert" || s.job == "upsert" || s.job == "bulk" {
			for _, x := range []string{"csv", "tsv", "nl"} {
				if s.call.Flags[x] == "true" {
					if kind != "json" {
						s.result.Detail = "--" + kind + " --" + x
						return nil, input
					}
					kind = x
				}
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, input
		}
		data = bytes.TrimPrefix(data, []byte{239, 187, 191})
		var fields map[string]string
		if s.job == "insert" || s.job == "upsert" {
			fields = map[string]string{}
		}
		records := recordCount(data, kind, fields)
		if s.job == "bulk" {
			s.result.Metrics["input_records"] = int64(records)
		}
		if records == 0 {
			return nil, input
		}
		if fields != nil {
			if pk := s.call.Flags["pk"]; pk != "" {
				if fields[fold(pk)] == "" {
					s.result.Detail = pk
					return nil, input
				}
				s.call.Flags["pk"] = fields[fold(pk)]
			}
			for i, col := range s.call.Lists["not-null"] {
				if fields[fold(col)] == "" {
					s.result.Detail = col
					return nil, input
				}
				s.call.Lists["not-null"][i] = fields[fold(col)]
			}
		}
		if kind == "json" && bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
			data = append(append([]byte("["), data...), 93)
		}
		name := filepath.Join(dir, "data"+strconv.Itoa(n+1)+"."+kind)
		if err := os.WriteFile(name, data, 0o600); err != nil {
			return nil, err
		}
		if s.job == "memory" || s.job == "save" {
			name += ":" + kind
		}
		names = append(names, name)
	}
	return names, nil
}
