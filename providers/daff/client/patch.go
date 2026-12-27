package client

import (
	"slices"
	"strings"
)

// Undo the named edits on both sides. The remaining columns and rows must
// agree in order, including hidden cells. Only explicit moves may change order.
func fits(base, delta, result table) bool {
	var spec []string
	if delta[0][0] == "!" {
		spec, delta = delta[0], delta[1:]
	}
	if len(delta) == 0 || delta[0][0] != "@@" {
		return false
	}
	before := unchanged(base, delta, spec, false)
	return before != nil && same(before, unchanged(result, delta, spec, true))
}

func unchanged(t, d table, spec []string, after bool) table {
	p := project(t, d, spec, after)
	if p == nil {
		return nil
	}
	// Match each displayed occurrence once, even for repeated values.
	edits := map[string][]int{}
	values := make([]string, len(p.cols))
	for n, r := range d[1:] {
		mark := r[0]
		if mark == "..." || mark == "+++" && !after || mark == "---" && after {
			continue
		}
		for i, j := range p.visible {
			values[i] = side(r, j, after)
		}
		k := strings.Join(values, "\x00")
		edits[k] = append(edits[k], n+1)
	}
	out := make(table, 1, len(t))
	for _, j := range p.order {
		out[0] = append(out[0], p.names[j])
	}
	moves := make(table, len(d))
	for _, row := range t[1:] {
		for i, j := range p.cols {
			values[i] = row[j]
		}
		k := strings.Join(values, "\x00")
		edit := 0
		if ids := edits[k]; len(ids) > 0 {
			edit = ids[0]
			if len(ids) == 1 {
				delete(edits, k)
			} else {
				edits[k] = ids[1:]
			}
		}
		if edit == 0 {
			for _, j := range p.added {
				if row[j] != "" {
					return nil
				}
			}
		}
		if edit != 0 && (d[edit][0] == "+++" || d[edit][0] == "---") {
			continue
		}
		restored := slices.Clone(row)
		if edit != 0 && after && strings.HasSuffix(d[edit][0], "->") {
			for i, j := range p.cols {
				restored[j] = side(d[edit], p.visible[i], false)
			}
		}
		var kept []string
		for _, j := range p.order {
			kept = append(kept, restored[j])
		}
		if edit != 0 && d[edit][0] == ":" {
			moves[edit] = kept
		} else {
			out = append(out, kept)
		}
	}
	if len(edits) > 0 {
		return nil
	}
	return append(out, moves...)
}

// A saved diff carries no ordered/unordered flag. Only a complete sequence
// of visible result rows can establish the requested order.
func completeOrder(d, result table) bool {
	if d[0][0] == "!" {
		d = d[1:]
	}
	if !slices.Equal(d[0][1:], result[0]) {
		return false
	}
	n := 1
	for _, r := range d[1:] {
		if r[0] == "---" {
			continue
		}
		if r[0] == "..." || n >= len(result) {
			return false
		}
		for j := range r[1:] {
			v := side(r, j+1, true)
			if v != result[n][j] {
				return false
			}
		}
		n++
	}
	return n == len(result)
}
