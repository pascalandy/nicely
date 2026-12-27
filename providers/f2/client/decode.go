package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (r request) decode(ctx context.Context, op string, data []byte) ([]Change, error) {
	var rows []row
	if json.Unmarshal(data, &rows) != nil || len(rows) == 0 || r.mapping != nil && len(rows) != len(r.mapping) {
		return nil, errDrift
	}
	changes := []Change{}
	seen := map[string]bool{}
	for _, v := range rows {
		if r.mapping != nil {
			base, err := filepath.Rel(r.cwd, v.Base)
			if err != nil || filepath.Join(r.cwd, base) != v.Base || v.Destination != "" {
				return nil, errDrift
			}
			target, err := filepath.Rel(r.cwd, v.Target)
			if err != nil || filepath.Join(r.cwd, target) != v.Target {
				return nil, errDrift
			}
			v.Base, v.Target = base, target
		}
		if v.Dir == nil || !safe(v.Base) || !safe(v.Source) || v.Source == "." || filepath.Base(v.Source) != v.Source || !safe(v.Target) || v.Target == "." {
			return nil, errDrift
		}
		from := filepath.Join(v.Base, v.Source)
		c := r.mapping[from]
		if r.mapping != nil {
			if c.From != from || c.To != v.Target || *v.Dir != c.info.IsDir() {
				return nil, errDrift
			}
		} else {
			dirs := op == "f2 directories" || op == "f2 clean"
			if v.Base != r.source || v.Destination != r.target || filepath.Base(v.Target) != v.Target || dirs != *v.Dir || strings.HasPrefix(v.Source, ".") {
				return nil, errDrift
			}
			name, ext := v.Source, ""
			if op == "f2 pair" {
				ext = filepath.Ext(name)
				name = strings.TrimSuffix(name, ext)
			}
			if !r.pattern.MatchString(name) {
				return nil, errDrift
			}
			want := r.pattern.ReplaceAllString(name, r.replacement) + ext
			if v.Target != want && (op != "f2 resolve" || !numbered(want, v.Target)) {
				return nil, errDrift
			}
			c = Change{From: from, To: filepath.Join(r.target, v.Target)}
			if v.Status == "unchanged" && from == c.To {
				continue
			}
			if err := c.prepare(ctx); err != nil {
				return nil, err
			}
			if c.info.IsDir() != dirs {
				return nil, errInvalid
			}
			if op == "f2 clean" {
				entries, err := os.ReadDir(from)
				if err != nil {
					return nil, err
				}
				if len(entries) > 0 {
					continue
				}
			}
		}
		if v.Status != "ok" || seen[c.From] {
			return nil, errDrift
		}
		if seen[c.To] {
			return nil, errOccupied
		}
		seen[c.From], seen[c.To] = true, true
		changes = append(changes, c)
	}
	for path := range seen {
		for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
			if seen[parent] {
				return nil, errInvalid
			}
		}
	}
	return changes, nil
}

func numbered(want, got string) bool {
	ext := filepath.Ext(want)
	suffix, ok := strings.CutPrefix(got, strings.TrimSuffix(want, ext)+"(")
	if !ok {
		return false
	}
	digits, ok := strings.CutSuffix(suffix, ")"+ext)
	n, err := strconv.Atoi(digits)
	return ok && err == nil && n > 0 && strconv.Itoa(n) == digits
}
