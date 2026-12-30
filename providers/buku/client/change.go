package client

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Write says where and how to run a change.
type Write struct {
	Database   string
	Dry, Force bool
}

// Change is what a write did, read back from the database.
type Change struct {
	Database string
	Created  bool
	Total    int
	// Bookmarks holds the new and changed records, and Removed the deleted ones.
	Bookmarks, Removed []Bookmark
	Added              int
}

// step is one run of buku with the records that it must leave.
type step struct {
	args []string
	want []Bookmark
}

func byURL(list []Bookmark) map[string]Bookmark {
	found := make(map[string]Bookmark, len(list))
	for _, b := range list {
		found[b.URL] = b
	}
	return found
}

// agrees compares records by address, which is unique, because a deletion moves an index.
func agrees(got, want []Bookmark) bool {
	have := byURL(got)
	return len(got) == len(want) && !slices.ContainsFunc(want, func(b Bookmark) bool { return !have[b.URL].same(b) })
}

// change plans a step, tries it on a private copy, then runs it on the database and reads the result back.
func (c Client) change(ctx context.Context, call provider.Call, w Write, create bool, plan func(c Client, dir string, before []Bookmark) (step, error)) (Change, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return Change{}, err
	}
	d, err := open(w.Database, create, true)
	if err != nil {
		return Change{}, err
	}
	if !w.Dry {
		free, err := d.hold(ctx)
		if err != nil {
			return Change{}, err
		}
		defer free()
		// Another write can end while this one waits.
		if d, err = open(w.Database, create, true); err != nil {
			return Change{}, err
		}
	}
	result := Change{Database: d.path, Created: d.missing}
	err = private(func(dir string) error {
		copied, before := filepath.Join(dir, "work.db"), []Bookmark{}
		if err := d.copyTo(copied); err != nil {
			return err
		}
		if !d.missing {
			if before, err = c.list(ctx, copied, d.path); err != nil {
				return err
			}
		}
		c.db = d.path
		s, err := plan(c, dir, before)
		if err != nil {
			return err
		}
		if s.args == nil {
			result.compare(before, before)
			return nil
		}
		after, err := c.apply(ctx, copied, d.path, s)
		if err != nil {
			return err
		}
		if !s.matches(after) {
			return errShape
		}
		if !w.Dry {
			if stamp(d.path) != d.stamp {
				return &CodeError{Code: CodeConflict, Detail: d.path}
			}
			if _, _, err := c.run(ctx, d.path, d.path, duplicate, s.args...); err != nil {
				return err
			}
			if after, err = c.again(ctx, dir, d.path); err != nil {
				return err
			}
			if !s.matches(after) {
				return &CodeError{Code: CodeConflict, Detail: d.path}
			}
		}
		result.compare(before, after)
		if s.ordered() {
			result.Bookmarks = moved(before, after)
		}
		return nil
	})
	return result, err
}

// duplicate is the note of buku for an address that the database holds already. An import then adds only the tags.
const duplicate = "already exists at index"

func (c Client) apply(ctx context.Context, file, subject string, s step) ([]Bookmark, error) {
	if _, _, err := c.run(ctx, file, subject, duplicate, s.args...); err != nil {
		return nil, err
	}
	return c.list(ctx, file, subject)
}

// again reads the changed database from a second private copy.
func (c Client) again(ctx context.Context, dir, path string) ([]Bookmark, error) {
	d, err := open(path, false, false)
	if err != nil {
		return nil, err
	}
	copied := filepath.Join(dir, "after.db")
	if err := d.copyTo(copied); err != nil {
		return nil, err
	}
	return c.list(ctx, copied, path)
}

func (r *Change) compare(before, after []Bookmark) {
	old, now := byURL(before), byURL(after)
	r.Total, r.Bookmarks, r.Removed = len(after), []Bookmark{}, []Bookmark{}
	for _, b := range after {
		was, known := old[b.URL]
		if !known {
			r.Added++
		}
		if !known || !was.same(b) {
			r.Bookmarks = append(r.Bookmarks, b)
		}
	}
	for _, b := range before {
		if _, stays := now[b.URL]; !stays {
			r.Removed = append(r.Removed, b)
		}
	}
}

func stored(tags []string) string { return "," + strings.Join(tags, ",") }

func validURL(url string) bool {
	return plain(url) && !strings.ContainsFunc(url, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// Add saves one address without opening it. A second add of the same address is refused, so a repeat adds nothing.
func (c Client) Add(ctx context.Context, call provider.Call, w Write, b Bookmark) (Change, error) {
	if !validURL(b.URL) {
		return Change{}, &InvalidError{Hint: "url", Detail: b.URL}
	}
	if !fits(b.Title) || !fits(b.Note) {
		return Change{}, &InvalidError{Hint: "text", Detail: b.Title + b.Note}
	}
	tags, err := tagged(b.Tags)
	if err != nil {
		return Change{}, err
	}
	b.Tags = tags
	return c.change(ctx, call, w, true, func(_ Client, _ string, before []Bookmark) (step, error) {
		if _, known := byURL(before)[b.URL]; known {
			return step{}, &CodeError{Code: CodeURLExists, Detail: b.URL}
		}
		args := []string{"--offline", "--add=" + b.URL, "--title=" + b.Title, "--comment=" + b.Note}
		if len(tags) > 0 {
			args = append(args, "--tag="+stored(tags))
		}
		return step{args, append(slices.Clone(before), b)}, nil
	})
}

// Edit holds the fields to change. A nil text stays as it is.
type Edit struct {
	URL, Title, Note       *string
	Tags, AddTags, Without []string
}

// Update changes the given fields of the records with these indexes. buku opens each page when no field is given.
func (c Client) Update(ctx context.Context, call provider.Call, w Write, words []string, e Edit) (Change, error) {
	indexes, err := numbers(words)
	if err != nil {
		return Change{}, err
	}
	fieldArgs := []string{}
	if e.URL != nil {
		if !validURL(*e.URL) {
			return Change{}, &InvalidError{Hint: "url", Detail: *e.URL}
		}
		// Without a title buku fetches the new page and can erase the saved title.
		if len(words) != 1 || e.Title == nil || !plain(*e.Title) {
			return Change{}, &InvalidError{Hint: "url_title", Detail: *e.URL}
		}
		fieldArgs = append(fieldArgs, "--url="+*e.URL)
	}
	for _, text := range []struct {
		flag  string
		value *string
	}{{"--title=", e.Title}, {"--comment=", e.Note}} {
		if text.value == nil {
			continue
		}
		if !fits(*text.value) {
			return Change{}, &InvalidError{Hint: "text", Detail: *text.value}
		}
		fieldArgs = append(fieldArgs, text.flag+*text.value)
	}
	for _, list := range []struct {
		tags *[]string
		args []string
	}{{&e.Tags, nil}, {&e.AddTags, []string{"--tag", "+"}}, {&e.Without, []string{"--tag", "-"}}} {
		tags, err := tagged(*list.tags)
		if err != nil {
			return Change{}, err
		}
		*list.tags = tags
		switch {
		case len(tags) == 0:
		case list.args == nil:
			fieldArgs = append(fieldArgs, "--tag="+stored(tags))
		default:
			fieldArgs = append(fieldArgs, append(list.args, stored(tags))...)
		}
	}
	if len(fieldArgs) == 0 {
		return Change{}, &InvalidError{Hint: "field", Detail: strings.Join(words, " ")}
	}
	return c.change(ctx, call, w, false, func(_ Client, _ string, before []Bookmark) (step, error) {
		if _, err := pick(before, indexes); err != nil {
			return step{}, err
		}
		if e.URL != nil {
			if other, exists := byURL(before)[*e.URL]; exists && other.Index != indexes[0] {
				return step{}, &CodeError{Code: CodeURLExists, Detail: *e.URL}
			}
		}
		want := slices.Clone(before)
		for i, b := range want {
			if slices.Contains(indexes, b.Index) {
				want[i] = e.on(b)
			}
		}
		return step{slices.Concat([]string{"-u"}, texts(indexes), fieldArgs), want}, nil
	})
}

func (e Edit) on(b Bookmark) Bookmark {
	if e.URL != nil {
		b.URL = *e.URL
	}
	if e.Title != nil {
		b.Title = *e.Title
	}
	if e.Note != nil {
		b.Note = *e.Note
	}
	if len(e.Tags) > 0 {
		b.Tags = e.Tags
	}
	b.Tags = slices.DeleteFunc(slices.Concat(b.Tags, e.AddTags), func(tag string) bool { return slices.Contains(e.Without, tag) })
	return b
}

func texts(indexes []int) []string {
	found := []string{}
	for _, i := range indexes {
		found = append(found, strconv.Itoa(i))
	}
	return found
}

// Remove deletes the records with these indexes. buku then gives the last records the free indexes.
func (c Client) Remove(ctx context.Context, call provider.Call, w Write, words []string) (Change, error) {
	indexes, err := numbers(words)
	if err != nil {
		return Change{}, err
	}
	return c.change(ctx, call, w, false, func(_ Client, _ string, before []Bookmark) (step, error) {
		if _, err := pick(before, indexes); err != nil {
			return step{}, err
		}
		if !w.Force {
			return step{}, &ConsentError{Count: len(indexes)}
		}
		want := slices.DeleteFunc(slices.Clone(before), func(b Bookmark) bool { return slices.Contains(indexes, b.Index) })
		return step{append([]string{"-d"}, texts(indexes)...), want}, nil
	})
}

// Rename replaces a tag everywhere. It reports true when some record had the new tag before.
func (c Client) Rename(ctx context.Context, call provider.Call, w Write, from, to string) (Change, bool, error) {
	names, err := tagged([]string{from})
	if err != nil {
		return Change{}, false, err
	}
	news, err := tagged([]string{to})
	if err != nil {
		return Change{}, false, err
	}
	if strings.HasPrefix(names[0], "-") || names[0] == news[0] {
		return Change{}, false, &InvalidError{Hint: "rename", Detail: from}
	}
	merged := false
	result, err := c.change(ctx, call, w, false, func(_ Client, _ string, before []Bookmark) (step, error) {
		want, found := slices.Clone(before), false
		for i, b := range want {
			merged = merged || slices.Contains(b.Tags, news[0])
			if at := slices.Index(b.Tags, names[0]); at >= 0 {
				found = true
				want[i].Tags = slices.Clone(b.Tags)
				want[i].Tags[at] = news[0]
			}
		}
		if !found {
			return step{}, &CodeError{Code: CodeTagNotFound, Detail: from}
		}
		// The space keeps a new tag with a dash from being an option. buku removes it.
		return step{[]string{"--replace", names[0], " " + news[0]}, want}, nil
	})
	return result, merged, err
}
