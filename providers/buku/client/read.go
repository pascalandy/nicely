package client

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

// textLimit bounds one argument of buku below the limit of the system.
const textLimit = 100_000

// Found holds records of one database.
type Found struct {
	Database  string
	Bookmarks []Bookmark
}

// read runs work on a private copy of an existing database.
func (c Client) read(ctx context.Context, call provider.Call, given string, work func(c Client, copied, path string) ([]Bookmark, error)) (Found, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return Found{}, err
	}
	d, err := open(given, false, false)
	if err != nil {
		return Found{}, err
	}
	found := Found{Database: d.path}
	err = private(func(dir string) error {
		copied := filepath.Join(dir, "work.db")
		if err := d.copyTo(copied); err != nil {
			return err
		}
		found.Bookmarks, err = work(c, copied, d.path)
		return err
	})
	return found, err
}

// List gives every record, or the ones with the given indexes.
func (c Client) List(ctx context.Context, call provider.Call, given string, words []string) (Found, error) {
	indexes, err := numbers(words)
	if err != nil {
		return Found{}, err
	}
	return c.read(ctx, call, given, func(c Client, copied, path string) ([]Bookmark, error) {
		all, err := c.list(ctx, copied, path)
		if err != nil || len(indexes) == 0 {
			return all, err
		}
		if _, err := pick(all, indexes); err != nil {
			return nil, err
		}
		return c.list(ctx, copied, path, indexes...)
	})
}

// numbers reads indexes. buku reads 0 as every record, so an index starts at 1.
func numbers(words []string) ([]int, error) {
	found := []int{}
	for _, word := range words {
		i, err := strconv.Atoi(word)
		if err != nil || i < 1 {
			return nil, &InvalidError{Hint: "index", Detail: word}
		}
		found = append(found, i)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// pick refuses an index without a record. buku skips it and exits 0.
func pick(all []Bookmark, indexes []int) ([]Bookmark, error) {
	found := []Bookmark{}
	for _, i := range indexes {
		at := slices.IndexFunc(all, func(b Bookmark) bool { return b.Index == i })
		if at < 0 {
			return nil, &CodeError{Code: CodeBookmarkNotFound, Detail: strconv.Itoa(i)}
		}
		found = append(found, all[at])
	}
	return found, nil
}

// Query selects records by their text.
type Query struct {
	Words            []string
	All, Regex, Deep bool
}

// Search finds words or expressions in the address, the title, the tags, and the note.
func (c Client) Search(ctx context.Context, call provider.Call, given string, q Query) (Found, error) {
	for _, word := range q.Words {
		if !plain(word) || len(q.Words) > 1 && strings.HasPrefix(word, "-") {
			// buku reads a word with a dash as an option, unless it is the only one.
			return Found{}, &InvalidError{Hint: "word", Detail: word}
		}
	}
	flag := "--sany"
	switch {
	case q.Regex:
		flag = "--sreg"
	case q.All && len(q.Words) > 1:
		// With one word, both searches agree. Only --sall gives the words blank and immutable another meaning.
		flag = "--sall"
	}
	args := []string{flag + "=" + q.Words[0]}
	if len(q.Words) > 1 {
		args = append([]string{flag}, q.Words...)
	}
	if q.Deep {
		args = append(args, "--deep")
	}
	return c.read(ctx, call, given, func(c Client, copied, path string) ([]Bookmark, error) {
		subject := path
		if q.Regex {
			subject = strings.Join(q.Words, " ")
		}
		return c.matches(ctx, copied, subject, args)
	})
}

// matches runs a search. Without a result, buku prints nothing.
func (c Client) matches(ctx context.Context, copied, subject string, args []string) ([]Bookmark, error) {
	text, _, err := c.run(ctx, copied, subject, "", append(args, "-j")...)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return []Bookmark{}, nil
	}
	return decode(text)
}

// Tagged finds the records with any of the tags, or with all of them.
func (c Client) Tagged(ctx context.Context, call provider.Call, given string, words []string, all bool) (Found, error) {
	tags, err := tagged(words)
	if err != nil {
		return Found{}, err
	}
	join := ","
	if all {
		join = " + "
	}
	for _, tag := range tags {
		// buku reads these as operators, also inside a tag.
		if fields := strings.Fields(tag); slices.Contains(fields, "+") || slices.Contains(fields, "-") {
			return Found{}, &InvalidError{Hint: "tag", Detail: tag}
		}
	}
	return c.read(ctx, call, given, func(c Client, copied, path string) ([]Bookmark, error) {
		found, err := c.matches(ctx, copied, path, []string{"--stag=" + strings.Join(tags, join)})
		// buku reads _ and % in a tag as wildcards, so a result must hold the tag itself.
		return slices.DeleteFunc(found, func(b Bookmark) bool {
			has := 0
			for _, tag := range fold(b.Tags) {
				if slices.Contains(tags, tag) {
					has++
				}
			}
			return has == 0 || all && has < len(tags)
		}), err
	})
}

// plain accepts a text that one argument can carry.
func plain(text string) bool {
	return strings.TrimSpace(text) != "" && fits(text)
}

func fits(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0) && len(text) <= textLimit
}

// tagged checks tags and gives them the form that buku stores.
func tagged(words []string) ([]string, error) {
	for _, word := range words {
		if !plain(word) || strings.ContainsAny(word, ",\n\r\t") {
			return nil, &InvalidError{Hint: "tag", Detail: word}
		}
	}
	return fold(words), nil
}
