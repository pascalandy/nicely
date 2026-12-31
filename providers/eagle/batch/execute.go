package batch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// ProgressEvent reports one processed item outcome to human progress listeners.
type ProgressEvent struct {
	Done    int
	Total   int
	Item    client.EagleItem
	Status  string
	Failure *ItemFailure
}

// Execute runs sequential inference and single-call Eagle updates for one plan.
func Execute(ctx context.Context, eagle EagleAPI, lm LMAPI, plan *PlanResult, cfg Config, progress func(ProgressEvent)) RunResult {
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
				res.StopReason = "deadline"
			} else {
				res.Interrupted = true
			}
			res.Counts.Remaining = totalCandidates - i
			break
		}
		status, fail, serviceFail := processCandidate(ctx, eagle, lm, plan.LibraryPath, plan.Reasoning, cand, cfg, prompt, backoff)
		if ctx.Err() != nil && fail == nil && status == "interrupted" {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				res.StoppedEarly = true
				res.StopReason = "deadline"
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
				progress(ProgressEvent{Done: i + 1, Total: totalCandidates, Item: cand.Item, Status: "failed", Failure: fail})
			}
			// Only server, transport, auth, and 5xx/429 failures trip the early stop
			// so per-item image or model content errors never block resume.
			if serviceFail {
				consecutiveServiceFailures++
				if consecutiveServiceFailures >= maxConsec {
					res.StoppedEarly = true
					res.StopReason = "service_failures"
					res.Counts.Remaining = totalCandidates - (i + 1)
					break
				}
			} else if fail.Stage == "infer" {
				consecutiveServiceFailures = 0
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
			progress(ProgressEvent{Done: i + 1, Total: totalCandidates, Item: cand.Item, Status: status})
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
) (string, *ItemFailure, bool) {
	item := cand.Item
	dataURL, err := loadImageWithRetries(ctx, libraryPath, item, cfg, eagle.ThumbnailPath, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil, false
		}
		if isServiceFailure(err) {
			return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "thumbnail", Message: err.Error()}, true
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "image", Message: err.Error()}, false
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
			return "interrupted", nil, false
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: "infer", Message: err.Error()}, isServiceFailure(err)
	}

	// Re-read before every write attempt to narrow the window for concurrent
	// user edits and preserve tags added between scan, inference, and retries.
	status, stage, err := commitUpdateWithRetries(ctx, eagle, cand, chatResult.Description, cfg, backoff)
	if err != nil {
		if ctx.Err() != nil {
			return "interrupted", nil, false
		}
		return "", &ItemFailure{ID: item.ID, Name: item.Name, Stage: stage, Message: err.Error()}, isServiceFailure(err)
	}
	return status, nil, false
}

func loadImageWithRetries(
	ctx context.Context,
	libraryPath string,
	item client.EagleItem,
	cfg Config,
	thumbFn func(context.Context, string) (string, error),
	backoff time.Duration,
) (string, error) {
	return retryCall(ctx, cfg.Retries, backoff, isRetryableEagleErr, func() (string, error) {
		return client.LoadImageDataURL(ctx, libraryPath, item, cfg.ImageSource, cfg.MaxImageDim, thumbFn)
	})
}

func inferWithRetries(ctx context.Context, lm LMAPI, req client.ChatRequest, reqTimeout time.Duration, retries int, backoff time.Duration) (client.ChatResult, error) {
	return retryCall(ctx, retries, backoff, isRetryableInferErr, func() (client.ChatResult, error) {
		callCtx := ctx
		cancel := func() {}
		if reqTimeout > 0 {
			callCtx, cancel = context.WithTimeout(ctx, reqTimeout)
		}
		defer cancel()
		return lm.DescribeImage(callCtx, req)
	})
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

func retryCall[T any](ctx context.Context, retries int, backoff time.Duration, retryable func(error) bool, fn func() (T, error)) (T, error) {
	var zero T
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if errors.Is(ctx.Err(), context.Canceled) {
			return zero, ctx.Err()
		}
		res, err := fn()
		if err == nil {
			return res, nil
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return zero, ctx.Err()
		}
		lastErr = err
		if ctx.Err() != nil || !retryable(err) || attempt == retries {
			return zero, lastErr
		}
		if sErr := sleepWithContext(ctx, backoff*time.Duration(1<<attempt)); sErr != nil {
			if errors.Is(sErr, context.DeadlineExceeded) {
				return zero, lastErr
			}
			return zero, sErr
		}
	}
	return zero, lastErr
}

func isServiceFailure(err error) bool {
	var unreach *client.UnreachableError
	if errors.As(err, &unreach) {
		return true
	}
	var lmUnreach *client.LMUnreachableError
	if errors.As(err, &lmUnreach) {
		return true
	}
	var inf *client.InferenceError
	if errors.As(err, &inf) {
		return inf.Transient
	}
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.Transient
}

func isRetryableInferErr(err error) bool {
	var inf *client.InferenceError
	if errors.As(err, &inf) {
		return inf.Transient
	}
	var lmUnreach *client.LMUnreachableError
	return errors.As(err, &lmUnreach) && lmUnreach.Transient
}

func isRetryableLMErr(err error) bool {
	var lmUnreach *client.LMUnreachableError
	return errors.As(err, &lmUnreach) && lmUnreach.Transient
}

func isRetryableEagleErr(err error) bool {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Transient
	}
	var unreach *client.UnreachableError
	return errors.As(err, &unreach) && unreach.Transient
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
