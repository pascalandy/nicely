package batch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// Execute runs sequential inference and single-call Eagle updates for one plan.
func Execute(ctx context.Context, eagle EagleAPI, lm LMAPI, plan *PlanResult, cfg Config, progress func(done, total int, item client.EagleItem, status string)) RunResult {
	res := RunResult{
		Folder:          plan.Folder,
		Tag:             cfg.Tag,
		Model:           cfg.Model,
		Reasoning:       cfg.Reasoning,
		ReplaceExisting: cfg.ReplaceExisting,
		Counts: RunCounts{
			Total:            plan.Counts.Total,
			AlreadyTagged:    plan.Counts.AlreadyTagged,
			AlreadyDescribed: plan.Counts.AlreadyDescribed,
			Unsupported:      plan.Counts.Unsupported,
			Deleted:          plan.Counts.Deleted,
			SkippedLimit:     plan.Counts.SkippedLimit,
		},
		Failures: []ItemFailure{},
	}
	prompt := strings.TrimSpace(cfg.SystemPrompt)
	if prompt == "" {
		prompt = DefaultPrompt
	}
	backoff := cfg.RetryBackoff
	if backoff <= 0 {
		backoff = 250 * time.Millisecond
	}
	maxConsec := cfg.MaxConsecutiveFailures
	if maxConsec <= 0 {
		maxConsec = 5
	}

	consecutiveFailures := 0
	totalCandidates := len(plan.Candidates)
	for i, cand := range plan.Candidates {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				res.StoppedEarly = true
			} else {
				res.Interrupted = true
			}
			res.Counts.Remaining = totalCandidates - i
			break
		}
		status, fail := processCandidate(ctx, eagle, lm, plan.LibraryPath, cand, cfg, prompt, backoff)
		if ctx.Err() != nil && fail == nil && status == "interrupted" {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				res.StoppedEarly = true
			} else {
				res.Interrupted = true
			}
			res.Counts.Remaining = totalCandidates - i
			break
		}
		if fail != nil {
			res.Counts.Failed++
			res.Failures = append(res.Failures, *fail)
			consecutiveFailures++
			if progress != nil {
				progress(i+1, totalCandidates, cand.Item, "failed")
			}
			if consecutiveFailures >= maxConsec {
				res.StoppedEarly = true
				res.Counts.Remaining = totalCandidates - (i + 1)
				break
			}
			continue
		}
		consecutiveFailures = 0
		switch status {
		case "described":
			res.Counts.Described++
		case "replaced":
			res.Counts.Replaced++
		case "already_tagged":
			res.Counts.AlreadyTagged++
		case "concurrent_edit":
			res.Counts.ConcurrentEdit++
		}
		if progress != nil {
			progress(i+1, totalCandidates, cand.Item, status)
		}
	}
	return res
}

func processCandidate(
	ctx context.Context,
	eagle EagleAPI,
	lm LMAPI,
	libraryPath string,
	cand Candidate,
	cfg Config,
	prompt string,
	backoff time.Duration,
) (string, *ItemFailure) {
	item := cand.Item
	dataURL, err := client.LoadImageDataURL(ctx, libraryPath, item, cfg.ImageSource, cfg.MaxImageDim, eagle.ThumbnailPath)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "image", Message: err.Error()}
	}

	chatResult, err := inferWithRetries(ctx, lm, client.ChatRequest{
		Model:           cfg.Model,
		SystemPrompt:    prompt,
		UserPrompt:      DefaultUserMessage,
		DataURL:         dataURL,
		Reasoning:       cfg.Reasoning,
		Temperature:     cfg.Temperature,
		MaxOutputTokens: cfg.MaxTokens,
	}, cfg.RequestTimeout, cfg.Retries, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "infer", Message: err.Error()}
	}

	// Re-read the item immediately before writing so concurrent user edits
	// and tag changes are never silently overwritten.
	fresh, err := getItemWithRetries(ctx, eagle, item.ID, cfg.Retries, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "reread", Message: err.Error()}
	}
	if fresh == nil || fresh.IsDeleted {
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "reread", Message: "item is missing or deleted before update"}
	}
	if slices.Contains(fresh.Tags, cfg.Tag) {
		return "already_tagged", nil
	}
	if !cfg.ReplaceExisting && strings.TrimSpace(fresh.Annotation) != "" {
		return "concurrent_edit", nil
	}
	if cfg.ReplaceExisting && fresh.Annotation != item.Annotation {
		return "concurrent_edit", nil
	}

	mergedTags := MergeTag(fresh.Tags, cfg.Tag)
	if err := updateItemWithRetries(ctx, eagle, item.ID, chatResult.Description, mergedTags, cfg.Retries, backoff); err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "update", Message: err.Error()}
	}
	if cand.Disposition == DispositionReplace {
		return "replaced", nil
	}
	return "described", nil
}

func inferWithRetries(ctx context.Context, lm LMAPI, req client.ChatRequest, reqTimeout time.Duration, retries int, backoff time.Duration) (client.ChatResult, error) {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if ctx.Err() != nil {
			return client.ChatResult{}, ctx.Err()
		}
		callCtx := ctx
		cancel := func() {}
		if reqTimeout > 0 {
			callCtx, cancel = context.WithTimeout(ctx, reqTimeout)
		}
		res, err := lm.DescribeImage(callCtx, req)
		cancel()
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return client.ChatResult{}, ctx.Err()
		}
		lastErr = err
		if !isRetryableInferErr(err) || attempt == retries {
			return client.ChatResult{}, lastErr
		}
		if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
			return client.ChatResult{}, err
		}
	}
	return client.ChatResult{}, lastErr
}

func getItemWithRetries(ctx context.Context, eagle EagleAPI, id string, retries int, backoff time.Duration) (*client.EagleItem, error) {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		item, err := eagle.GetItem(ctx, id)
		if err == nil {
			return item, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = err
		if !isRetryableEagleErr(err) || attempt == retries {
			return nil, lastErr
		}
		if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func updateItemWithRetries(ctx context.Context, eagle EagleAPI, id, annotation string, tags []string, retries int, backoff time.Duration) error {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		_, err := eagle.UpdateItem(ctx, id, annotation, tags)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = err
		if !isRetryableEagleErr(err) || attempt == retries {
			return lastErr
		}
		if err := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); err != nil {
			return err
		}
	}
	return lastErr
}

func isRetryableInferErr(err error) bool {
	var inf *client.InferenceError
	if errors.As(err, &inf) {
		return inf.Transient
	}
	return false
}

func isRetryableEagleErr(err error) bool {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Transient
	}
	var unreach *client.UnreachableError
	return errors.As(err, &unreach)
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// FormatProgress renders a concise human-readable stderr progress line.
func FormatProgress(done, total int, item client.EagleItem, status string) string {
	return fmt.Sprintf("[%d/%d] %s (%s): %s", done, total, item.Name, item.ID, status)
}
