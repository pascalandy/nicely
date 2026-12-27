package client

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Tag counts the bookmarks that carry one name.
type Tag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

var tagLine = regexp.MustCompile(`^\s*[0-9]+\. (.+) \(([0-9]+)\)$`)

// Tags reads Buku's numbered list and checks it against the same snapshot.
func (c Client) Tags(ctx context.Context, call provider.Call, given string) (string, []Tag, error) {
	tags := []Tag{}
	found, err := c.read(ctx, call, given, func(c Client, copied, path string) ([]Bookmark, error) {
		all, err := c.list(ctx, copied, path)
		if err != nil {
			return nil, err
		}
		counts := map[string]int{}
		for _, b := range all {
			for _, name := range b.Tags {
				counts[name]++
			}
		}
		if len(counts) == 0 {
			return all, nil
		}
		text, _, err := c.run(ctx, copied, path, "", "-t")
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(strings.TrimSpace(text)) {
			m := tagLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
			if m == nil {
				return nil, errShape
			}
			n, err := strconv.Atoi(m[2])
			if err != nil || n < 1 || counts[m[1]] != n {
				return nil, errShape
			}
			tags = append(tags, Tag{m[1], n})
			delete(counts, m[1])
		}
		if len(counts) != 0 {
			return nil, errShape
		}
		return all, nil
	})
	return found.Database, tags, err
}

// Random returns at most one record from the private copy.
func (c Client) Random(ctx context.Context, call provider.Call, given string) (Found, error) {
	return c.read(ctx, call, given, func(c Client, copied, path string) ([]Bookmark, error) {
		all, err := c.list(ctx, copied, path)
		if err != nil || len(all) == 0 {
			return all, err
		}
		got, err := c.matches(ctx, copied, path, []string{"-p", "--random", "1"})
		if err != nil {
			return nil, err
		}
		if len(got) != 1 {
			return nil, errShape
		}
		want, err := pick(all, []int{got[0].Index})
		if err != nil || !got[0].same(want[0]) {
			return nil, errShape
		}
		return got, nil
	})
}
