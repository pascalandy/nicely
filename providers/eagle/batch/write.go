package batch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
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
		if !cfg.ReplaceExisting && strings.TrimSpace(fresh.Annotation) != "" {
			return "concurrent_edit", "", nil
		}
		if cfg.ReplaceExisting && fresh.Annotation != item.Annotation {
			return "concurrent_edit", "", nil
		}

		mergedTags := MergeTag(fresh.Tags, cfg.Tag)
		if _, err := eagle.UpdateItem(ctx, item.ID, description, mergedTags); err == nil {
			return successStatus, "", nil
		} else {
			if ctx.Err() != nil {
				return "interrupted", "", ctx.Err()
			}
			lastStage, lastErr = "update", err
			if !isRetryableEagleErr(err) || attempt == cfg.Retries {
				return "", lastStage, lastErr
			}
			if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
				return "interrupted", "", err
			}
		}
	}
	return "", lastStage, lastErr
}
