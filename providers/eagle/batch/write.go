package batch

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// commit saves the description and the marker of one item, with retries.
// It returns the item status, or the stage that failed with its error.
func (r *runner) commit(ctx context.Context, w *work) (string, string, error) {
	for attempt := 0; ; attempt++ {
		status, stage, err := r.tryCommit(ctx, w)
		if err == nil {
			return status, "", nil
		}
		if ctx.Err() != nil || !isRetryableEagleErr(err) || attempt >= r.cfg.Retries {
			return "", stage, err
		}
		if err := sleepWithContext(ctx, r.backoff*time.Duration(1<<attempt)); err != nil {
			return "", stage, err
		}
	}
}

// sentUpdate is the last update sent for one item, and what a read right after it showed.
type sentUpdate struct {
	tags []string
	// seen is nil when that read failed, so the outcome of the update is unknown.
	seen *client.EagleItem
	// partial reports that Eagle saved a part of the update, or may have.
	partial bool
}

func (r *runner) tryCommit(ctx context.Context, w *work) (string, string, error) {
	// Two libraries can hold the same item ID, so a found item proves nothing.
	if err := r.checkLibrary(ctx); err != nil {
		return "", "reread", err
	}
	fresh, err := r.eagle.GetItem(ctx, w.cand.Item.ID)
	if err != nil {
		return "", "reread", err
	}
	if fresh == nil || fresh.IsDeleted {
		return "", "reread", errors.New("item is missing or deleted before update")
	}
	done := "described"
	if w.cand.Disposition == DispositionReplace {
		done = "replaced"
	}
	planned := w.cand.Item.Annotation
	ours, missing := w.reconcile(fresh)
	switch {
	case ours && len(missing) == 0 && sameText(fresh.Annotation, w.description) && slices.Contains(fresh.Tags, r.cfg.Tag):
		return done, "", nil
	case !ours && slices.Contains(fresh.Tags, r.cfg.Tag):
		return "already_tagged", "", nil
	case !ours && w.sent != nil && w.sent.partial && w.sent.seen != nil:
		// The text changed after the damaged save, even if it is blank again.
		return "concurrent_edit", "", nil
	case !ours && fresh.Annotation != planned && strings.TrimSpace(fresh.Annotation+planned) != "":
		return "concurrent_edit", "", nil
	}

	tags := MergeTag(fresh.Tags, r.cfg.Tag)
	for _, tag := range missing {
		tags = MergeTag(tags, tag)
	}
	w.sent = &sentUpdate{tags: tags, partial: true}
	_, sendErr := r.eagle.UpdateItem(ctx, w.cand.Item.ID, w.description, tags)

	// Neither an accepted nor a refused update proves what Eagle saved.
	saved, err := r.eagle.GetItem(ctx, w.cand.Item.ID)
	if err == nil && saved == nil {
		err = errors.New("item is missing after update")
	}
	if err == nil {
		if sameText(saved.Annotation, w.description) && len(without(tags, saved.Tags)) == 0 {
			return done, "", nil
		}
		w.sent.seen = saved
		// Only a blank or cut text can be damage. Any other text is a user edit.
		damaged := strings.HasPrefix(strings.TrimSpace(w.description), strings.TrimSpace(saved.Annotation))
		changed := saved.Annotation != planned || slices.Contains(saved.Tags, r.cfg.Tag) || len(without(fresh.Tags, saved.Tags)) > 0
		w.sent.partial = changed && (damaged || saved.Annotation == planned)
	}
	switch {
	case sendErr != nil:
		return "", "update", sendErr
	case err != nil:
		return "", "verify", err
	}
	return "", "verify", &client.APIError{
		Endpoint: "/api/v2/item/get", StatusCode: http.StatusOK, Transient: true,
		Message: "Eagle did not keep the description and every tag after the update",
	}
}

// reconcile compares an item with the last update sent for it. It reports whether
// its text is the result of that update, and which sent tags Eagle did not keep.
// Any later difference is a user edit, so it never counts as ours.
func (w *work) reconcile(fresh *client.EagleItem) (bool, []string) {
	switch {
	case w.sent == nil || !w.sent.partial:
		return false, nil
	case w.sent.seen == nil:
		return sameText(fresh.Annotation, w.description), without(w.sent.tags, fresh.Tags)
	}
	return fresh.Annotation == w.sent.seen.Annotation, without(without(w.sent.tags, w.sent.seen.Tags), fresh.Tags)
}

func sameText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

// without returns the values of all that have does not hold.
func without(all, have []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(v string) bool { return slices.Contains(have, v) })
}
