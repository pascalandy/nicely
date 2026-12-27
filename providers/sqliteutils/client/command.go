package client

import (
	"regexp"
	"strconv"
	"strings"
)

var binding = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*$")

// Keep options ahead of the terminator even when an operand looks like a flag.
func (s *session) arguments(db, dir string) ([]string, error) {
	a, f := s.call.Args, s.call.Flags
	opt := []string{s.job}
	var pos []string
	for _, p := range s.call.Lists["param"] {
		key, value, ok := strings.Cut(p, "=")
		if !ok || !binding.MatchString(key) {
			s.result.Detail = "--param " + p
			return nil, input
		}
		opt = append(opt, "-p", key, value)
	}
	for _, flag := range []string{"column", "not-null"} {
		for _, v := range s.call.Lists[flag] {
			if !validName(v) {
				s.result.Detail = "--" + flag + " " + v
				return nil, input
			}
		}
	}
	for _, x := range []string{"limit", "offset"} {
		if v := f[x]; v != "" {
			if n, err := strconv.Atoi(v); err != nil || n < 0 {
				s.result.Detail = "--" + x + " " + v
				return nil, input
			}
			if s.job == "rows" {
				opt = append(opt, "--"+x, v)
			}
		}
	}
	if s.job == "search" {
		// Search has no offset in 4.4. Fetch at most the requested prefix.
		if f["limit"] != "" {
			limit, _ := strconv.Atoi(f["limit"])
			offset, _ := strconv.Atoi(f["offset"])
			if limit > int(^uint(0)>>1)-offset {
				s.result.Detail = "--limit + --offset"
				return nil, input
			}
			if limit != 0 {
				limit += offset
			}
			opt = append(opt, "--limit", strconv.Itoa(limit))
		}
	}
	switch f["format"] {
	case "", "json", "csv", "tsv", "table", "nl":
	default:
		s.result.Detail = "--format " + f["format"]
		return nil, input
	}
	switch s.job {
	case "query", "execute", "bulk", "memory", "create-view":
		sql := a[1]
		if s.job == "create-view" {
			sql = a[2]
			if !validName(a[1]) {
				s.result.Detail = a[1]
				return nil, input
			}
		}
		s.result.Detail = sql
		if !validSQL(sql, s.job == "execute" || s.job == "bulk") {
			return nil, sqlError
		}
		if s.job == "execute" {
			opt[0] = "query"
		}
		if s.job == "bulk" {
			files, err := s.files(dir, a[2])
			if err != nil {
				return nil, err
			}
			pos = []string{db, sql, files[0]}
		}
		if s.job == "memory" {
			files, err := s.files(dir, a[0])
			if err != nil {
				return nil, err
			}
			opt = append(opt, "--no-detect-types")
			pos = append(files, sql)
		}
	case "save":
		if len(a) != 2 {
			return nil, input
		}
		files, err := s.files(dir, a[1])
		if err != nil {
			return nil, err
		}
		opt = []string{"memory", "--no-detect-types", "--save", db}
		pos = files
	case "insert", "upsert", "insert-files":
		if !validName(a[1]) {
			s.result.Detail = a[1]
			return nil, input
		}
		files, err := s.files(dir, a[2])
		if err != nil {
			return nil, err
		}
		a = append(a[:2], files...)
		s.call.Args = a
		if s.job != "insert-files" {
			opt = append(opt, "--silent")
		}
		if f["ignore"] == "true" && f["replace"] == "true" {
			s.result.Detail = "--ignore --replace"
			return nil, input
		}
		if f["csv"] == "true" || f["tsv"] == "true" {
			opt = append(opt, "--no-detect-types")
		}
	case "search":
		if !validName(a[1]) || strings.TrimSpace(a[2]) == "" {
			s.result.Detail = strings.Join(a[1:], " ")
			return nil, input
		}
	default:
		for _, v := range a[1:] {
			if !validName(v) {
				s.result.Detail = v
				return nil, input
			}
		}
		if s.job == "create-table" && (len(a)-2)%2 != 0 || s.job == "add-foreign-keys" && (len(a)-1)%4 != 0 {
			s.result.Detail = strings.Join(a[1:], " ")
			return nil, input
		}
		if s.job == "analyze-tables" {
			opt = append(opt, "--save")
		}
	}
	for _, x := range []string{"csv", "tsv", "nl", "unique", "alter", "ignore", "replace", "truncate"} {
		if f[x] == "true" {
			opt = append(opt, "--"+x)
		}
	}
	if s.job == "transform" && f["type"] == "" && f["rename"] == "" && f["drop"] == "" && f["pk"] == "" {
		s.result.Detail = "--type --rename --pk --drop"
		return nil, input
	}
	if err := s.checkObjects(db); err != nil {
		return nil, err
	}
	if pos == nil {
		pos = append([]string{db}, a[1:]...)
	}
	for _, flag := range []string{"column", "not-null"} {
		for _, v := range s.call.Lists[flag] {
			opt = append(opt, "--"+flag, v)
		}
	}
	for _, x := range []string{"pk", "type", "rename", "drop"} {
		if v := f[x]; v != "" {
			parts := []string{v}
			if x == "type" || x == "rename" {
				parts = strings.SplitN(v, ":", 2)
			}
			for _, p := range parts {
				if !validName(p) {
					s.result.Detail = "--" + x + " " + v
					return nil, input
				}
			}
			opt = append(opt, "--"+x)
			opt = append(opt, parts...)
		}
	}
	return append(append(opt, "--"), pos...), nil
}
