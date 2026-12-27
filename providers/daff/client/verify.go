package client

import "strings"

// Daff trims trailing empty columns and rows. No populated cell may disappear.
func validTrim(src, dst table) bool {
	if len(dst) > len(src) || len(dst[0]) > len(src[0]) {
		return false
	}
	for i, row := range src {
		for j, cell := range row {
			if i < len(dst) && j < len(dst[0]) {
				if dst[i][j] != cell {
					return false
				}
			} else if cell != "" {
				return false
			}
		}
	}
	return true
}

// Daff 1.4.2 can append the same inserted row twice. Bound the multiplicity
// of each complete row by the greatest count in any one input.
func validMerge(inputs []table, result table) bool {
	if same(inputs[1], inputs[2]) {
		return same(inputs[1], result)
	}
	if same(inputs[0], inputs[1]) {
		return same(inputs[2], result)
	}
	if same(inputs[0], inputs[2]) {
		return same(inputs[1], result)
	}
	counts := map[string]int{}
	for _, t := range inputs {
		seen := map[string]int{}
		for _, row := range t[1:] {
			key := strings.Join(row, "\x00")
			seen[key]++
			counts[key] = max(counts[key], seen[key])
		}
	}
	seen := map[string]int{}
	for _, row := range result[1:] {
		key := strings.Join(row, "\x00")
		seen[key]++
		if seen[key] > max(1, counts[key]) {
			return false
		}
	}
	return true
}
