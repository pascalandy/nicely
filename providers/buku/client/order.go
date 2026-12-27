package client

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Order exchanges two indexes or renumbers the database by title.
func (c Client) Order(ctx context.Context, call provider.Call, w Write, words []string) (Change, error) {
	indexes, err := numbers(words)
	if err != nil {
		return Change{}, err
	}
	if len(words) > 0 && len(indexes) != 2 {
		return Change{}, &InvalidError{Hint: "distinct", Detail: strings.Join(words, " ")}
	}
	return c.change(ctx, call, w, false, func(c Client, dir string, before []Bookmark) (step, error) {
		want := slices.Clone(before)
		if len(indexes) == 2 {
			if _, err := pick(before, indexes); err != nil {
				return step{}, err
			}
			for i, b := range want {
				switch b.Index {
				case indexes[0]:
					want[i].Index = indexes[1]
				case indexes[1]:
					want[i].Index = indexes[0]
				}
			}
			return step{append([]string{"--swap"}, texts(indexes)...), want}, nil
		}
		if len(before) == 0 {
			return step{}, nil
		}
		sorted, err := c.matches(ctx, filepath.Join(dir, "work.db"), w.Database, []string{"-p", "--order", "title"})
		if err != nil {
			return step{}, err
		}
		if !agrees(sorted, before) {
			return step{}, errShape
		}
		for i := range sorted {
			sorted[i].Index = i + 1
		}
		return step{[]string{"--reorder", "title"}, sorted}, nil
	})
}

func (s step) ordered() bool {
	return len(s.args) > 0 && (s.args[0] == "--swap" || s.args[0] == "--reorder")
}

func (s step) matches(after []Bookmark) bool {
	if !agrees(after, s.want) {
		return false
	}
	return !s.ordered() || len(moved(s.want, after)) == 0
}

func moved(before, after []Bookmark) []Bookmark {
	old := byURL(before)
	changed := []Bookmark{}
	for _, b := range after {
		if old[b.URL].Index != b.Index {
			changed = append(changed, b)
		}
	}
	return changed
}
