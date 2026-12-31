package batch

import (
	"context"
	"errors"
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
