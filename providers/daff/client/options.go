package client

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

func (w work) options(tables []table) ([]string, error) {
	var opts []string
	ids, ignored := w.call.Lists["id"], w.call.Lists["ignore"]
	for _, t := range tables {
		var idx []int
		for _, name := range append(slices.Clone(ids), ignored...) {
			w.Column = name
			i := slices.Index(t[0], name)
			if name == "" || i < 0 || slices.Contains(t[0][i+1:], name) {
				return nil, w.bad("column", 1)
			}
			if slices.Contains(ids, name) {
				if slices.Contains(ignored, name) {
					return nil, w.bad("overlap", 1)
				}
				idx = append(idx, i)
			}
		}
		if len(idx) > 0 {
			seen := map[string]bool{}
			for i, row := range t[1:] {
				var parts []string
				for _, j := range idx {
					parts = append(parts, row[j])
				}
				k := strings.Join(parts, "\x00")
				if seen[k] {
					w.Column = strings.Join(ids, ", ")
					return nil, w.bad("duplicate", i+2)
				}
				seen[k] = true
			}
		}
	}
	w.Comparison = "exact"
	for _, flag := range []string{"id", "ignore"} {
		for _, name := range w.call.Lists[flag] {
			opts = append(opts, "--"+flag, name)
		}
	}
	if len(ignored) > 0 {
		w.Comparison = "projected"
	}
	for _, flag := range []string{"all", "unordered", "ignore-case", "ignore-whitespace"} {
		if w.call.Flags[flag] == "true" {
			opts = append(opts, "--"+flag)
			if flag != "all" {
				w.Comparison = "daff"
			}
		}
	}
	for _, flag := range []string{"context", "context-columns", "ignore-epsilon"} {
		v, set := w.call.Flags[flag]
		if !set {
			continue
		}
		w.Column = flag
		if flag == "ignore-epsilon" {
			n, e := strconv.ParseFloat(v, 64)
			if e != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
				return nil, w.bad("option", 0)
			}
			w.Comparison = "daff"
		} else if _, e := strconv.ParseUint(v, 10, 31); e != nil || w.call.Flags["all"] == "true" {
			return nil, w.bad("option", 0)
		}
		opts = append(opts, "--"+flag, v)
	}
	return opts, nil
}

func (w work) different(a, b, delta table) bool {
	if w.Comparison == "daff" {
		if delta[0][0] == "!" || w.Added+w.Removed+w.Changed > 0 {
			return true
		}
		return slices.ContainsFunc(delta, func(row []string) bool { return row[0] == ":" })
	}
	for _, name := range w.call.Lists["ignore"] {
		a = a.without(name)
		b = b.without(name)
	}
	return !same(a, b)
}
