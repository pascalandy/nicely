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

func (r *runner) tryCommit(ctx context.Context, w *work) (string, string, error) {
	planned, tag := w.cand.Item, r.cfg.Tag
	// Two libraries can hold the same item ID, so a found item proves nothing.
	if err := r.checkLibrary(ctx); err != nil {
		return "", "reread", err
	}
	fresh, err := r.eagle.GetItem(ctx, planned.ID)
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
	blank := strings.TrimSpace(fresh.Annotation) == ""
	// Only an update sent earlier makes matching text ours. A user can type the same.
	ours := w.wrote && sameText(fresh.Annotation, w.description)
	untouched := fresh.Annotation == planned.Annotation ||
		(blank && (w.wrote || strings.TrimSpace(planned.Annotation) == ""))
	tagged := slices.Contains(fresh.Tags, tag)
	switch {
	case ours && tagged && containsAll(fresh.Tags, w.lostTags):
		return done, "", nil
	case tagged && (!w.wrote || (!ours && !untouched)):
		return "already_tagged", "", nil
	case !ours && !untouched:
		return "concurrent_edit", "", nil
	}

	tags := MergeTag(fresh.Tags, tag)
	for _, lost := range w.lostTags {
		tags = MergeTag(tags, lost)
	}
	w.wrote = true
	if _, err := r.eagle.UpdateItem(ctx, planned.ID, w.description, tags); err != nil {
		return "", "update", err
	}
	if err := r.verifySaved(ctx, w, tags); err != nil {
		return "", "verify", err
	}
	return done, "", nil
}

// verifySaved reads the item back, because an accepted update is not proof that
// Eagle kept the text, the marker, and the earlier tags.
func (r *runner) verifySaved(ctx context.Context, w *work, tags []string) error {
	saved, err := r.eagle.GetItem(ctx, w.cand.Item.ID)
	if err != nil {
		return err
	}
	if saved == nil {
		return errors.New("item is missing after update")
	}
	if containsAll(saved.Tags, tags) && sameText(saved.Annotation, w.description) {
		return nil
	}
	w.lostTags = tags
	return &client.APIError{
		Endpoint: "/api/v2/item/get", StatusCode: http.StatusOK, Transient: true,
		Message: "Eagle did not keep the description and every tag after the update",
	}
}

func sameText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func containsAll(have, want []string) bool {
	return !slices.ContainsFunc(want, func(t string) bool { return !slices.Contains(have, t) })
}
