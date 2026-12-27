package client

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// ClearTags removes every tag from one bookmark without editing any other field.
func (c Client) ClearTags(ctx context.Context, call provider.Call, w Write, words []string, e Edit) (Change, error) {
	if len(words) != 1 || e.URL != nil || e.Title != nil || e.Note != nil || len(e.Tags)+len(e.AddTags)+len(e.Without) != 0 {
		return Change{}, &InvalidError{Hint: "clear_tags", Detail: strings.Join(words, " ")}
	}
	indexes, err := numbers(words)
	if err != nil {
		return Change{}, err
	}
	return c.change(ctx, call, w, false, func(_ Client, _ string, before []Bookmark) (step, error) {
		return clearTags(before, indexes[0])
	})
}

// clearTags removes the tags read from the private copy. A bare --tag can fetch the page.
func clearTags(before []Bookmark, index int) (step, error) {
	at := slices.IndexFunc(before, func(b Bookmark) bool { return b.Index == index })
	if at < 0 {
		return step{}, &CodeError{Code: CodeBookmarkNotFound, Detail: strconv.Itoa(index)}
	}
	tags := before[at].Tags
	if len(tags) == 0 {
		// A nil argument list skips both the rehearsal and the write.
		return step{want: before}, nil
	}
	if _, err := tagged(tags); err != nil {
		return step{}, err
	}
	want := slices.Clone(before)
	want[at].Tags = []string{}
	return step{[]string{"-u", strconv.Itoa(index), "--tag", "-", stored(tags)}, want}, nil
}
