package client

import (
	"slices"
	"strings"
)

// patchColumns projects both tables onto the columns that survive a patch.
// A moved column is compared by name, separately from the ordered columns.
type patchColumns struct {
	names                       []string
	cols, visible, added, order []int
}

func project(t, d table, spec []string, after bool) *patchColumns {
	var cols, visible, added, moved []int
	names := slices.Clone(t[0])
	omit := make([]bool, len(names))
	for i, name := range d[0] {
		if i == 0 || name == "..." {
			continue
		}
		mark := ""
		if spec != nil {
			mark = strings.TrimPrefix(spec[i], ":")
		}
		if mark == "+++" && !after || mark == "---" && after {
			continue
		}
		old := name
		if strings.HasPrefix(mark, "(") && strings.HasSuffix(mark, ")") {
			old = mark[1 : len(mark)-1]
		}
		if !after {
			name = old
		}
		j := slices.Index(t[0], name)
		if j < 0 {
			return nil
		}
		names[j] = old
		if spec != nil && strings.HasPrefix(spec[i], ":") {
			omit[j] = true
			moved = append(moved, j)
		}
		if mark == "+++" || mark == "---" {
			omit[j] = true
			if after {
				added = append(added, j)
			}
		}
		cols = append(cols, j)
		visible = append(visible, i)
	}
	// Keep unmarked columns in their original order, then compare moved ones by name.
	var order []int
	for j := range names {
		if !omit[j] {
			order = append(order, j)
		}
	}
	if after && len(moved) > 0 && !slices.IsSorted(cols) {
		return nil
	}
	order = append(order, moved...)
	return &patchColumns{names, cols, visible, added, order}
}

func side(r []string, j int, after bool) string {
	v := r[j]
	if strings.HasSuffix(r[0], "->") {
		if old, next, ok := strings.Cut(v, r[0]); ok {
			if after {
				return next
			}
			return old
		}
	}
	return v
}
