package batch

import (
	"context"
	"errors"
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
		Reasoning:       plan.Reasoning,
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

	consecutiveServiceFailures := 0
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
		status, fail := processCandidate(ctx, eagle, lm, plan.LibraryPath, plan.Reasoning, cand, cfg, prompt, backoff)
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
			if progress != nil {
				progress(i+1, totalCandidates, cand.Item, "failed")
			}
			// Local unreadable image files do not indicate server failure,
			// so only service stages advance the consecutive-failure stop.
			if fail.Stage != "image" {
				consecutiveServiceFailures++
				if consecutiveServiceFailures >= maxConsec {
					res.StoppedEarly = true
					res.Counts.Remaining = totalCandidates - (i + 1)
					break
				}
			}
			continue
		}
		consecutiveServiceFailures = 0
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
	effectiveReasoning string,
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
		Reasoning:       effectiveReasoning,
		Temperature:     cfg.Temperature,
		MaxOutputTokens: cfg.MaxTokens,
	}, cfg.RequestTimeout, cfg.Retries, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "infer", Message: err.Error()}
	}

	// Re-read before every write attempt to narrow the window for concurrent
	// user edits and preserve tags added between scan, inference, and retries.
	status, stage, err := commitUpdateWithRetries(ctx, eagle, cand, chatResult.Description, cfg, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: stage, Message: err.Error()}
	}
	return status, nil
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
			if fresh.Annotation == description {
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
