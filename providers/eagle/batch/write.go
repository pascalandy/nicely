package batch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

func commitUpdateWithRetries(
	ctx context.Context,
	eagle EagleAPI,
	cand Candidate,
	description string,
	cfg Config,
	backoff time.Duration,
) (string, string, error) {
	item := cand.Item
	successStatus := "described"
	if cand.Disposition == DispositionReplace {
		successStatus = "replaced"
	}

	var lastStage string
	var lastErr error
	for attempt := 0; attempt <= cfg.Retries; attempt++ {
		if ctx.Err() != nil {
			return "interrupted", "", ctx.Err()
		}
		fresh, err := eagle.GetItem(ctx, item.ID)
		if err != nil {
			if ctx.Err() != nil {
				return "interrupted", "", ctx.Err()
			}
			lastStage, lastErr = "reread", err
			if !isRetryableEagleErr(err) || attempt == cfg.Retries {
				return "", lastStage, lastErr
			}
			if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
				return "interrupted", "", err
			}
			continue
		}
		if fresh == nil || fresh.IsDeleted {
			return "", "reread", errors.New("item is missing or deleted before update")
		}
		if slices.Contains(fresh.Tags, cfg.Tag) {
			if strings.TrimSpace(fresh.Annotation) == strings.TrimSpace(description) {
				return successStatus, "", nil
			}
			return "already_tagged", "", nil
		}
		// Our own text without the tag is an incomplete write to finish, not a user edit.
		ours := strings.TrimSpace(fresh.Annotation) == strings.TrimSpace(description)
		if !ours && !cfg.ReplaceExisting && strings.TrimSpace(fresh.Annotation) != "" {
			return "concurrent_edit", "", nil
		}
		if !ours && cfg.ReplaceExisting && fresh.Annotation != item.Annotation {
			return "concurrent_edit", "", nil
		}

		mergedTags := MergeTag(fresh.Tags, cfg.Tag)
		stage := "update"
		_, err = eagle.UpdateItem(ctx, item.ID, description, mergedTags)
		if err == nil {
			stage = "verify"
			err = verifyTag(ctx, eagle, item.ID, cfg.Tag)
		}
		if err == nil {
			return successStatus, "", nil
		}
		if ctx.Err() != nil {
			return "interrupted", "", ctx.Err()
		}
		lastStage, lastErr = stage, err
		if !isRetryableEagleErr(err) || attempt == cfg.Retries {
			return "", lastStage, lastErr
		}
		if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
			return "interrupted", "", err
		}
	}
	return "", lastStage, lastErr
}

// verifyTag reads the item back, because an accepted update is not proof that
// Eagle kept the marker. A lost marker makes a later run describe the item again.
func verifyTag(ctx context.Context, eagle EagleAPI, id, tag string) error {
	saved, err := eagle.GetItem(ctx, id)
	if err != nil {
		return err
	}
	if saved == nil {
		return errors.New("item is missing after update")
	}
	if !slices.Contains(saved.Tags, tag) {
		return &client.APIError{Endpoint: "/api/v2/item/get", StatusCode: 200, Message: "Eagle did not keep the marker tag after the update", Transient: true}
	}
	return nil
}
