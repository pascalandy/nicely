package batch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// ProgressEvent reports one processed item, or one wait for a lost service.
type ProgressEvent struct {
	Done     int
	Total    int
	Item     client.EagleItem
	Status   string
	Failure  *ItemFailure
	Recovery *Recovery
}

// work is one candidate with what earlier attempts learned about it.
type work struct {
	cand Candidate
	// description survives a failed write, so a retry never pays for inference twice.
	description string
	// requests counts inference requests, which all passes share as one budget.
	requests int
	sent     *sentUpdate
	failure  *ItemFailure
}

type attemptResult struct {
	status string
	err    error
	stage  string
}

type runner struct {
	eagle       EagleAPI
	lm          LMAPI
	plan        *PlanResult
	cfg         Config
	prompt      string
	reasoning   string
	backoff     time.Duration
	maxConsec   int
	consecutive int
	progress    func(ProgressEvent)
}

// Execute runs sequential inference and single-call Eagle updates for one plan.
// A lost service pauses the run until it answers again, and failed items get
// new attempts after the others. Both are bounded, so the run always ends.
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
	if progress == nil {
		progress = func(ProgressEvent) {}
	}
	r := &runner{
		eagle: eagle, lm: lm, plan: plan, cfg: cfg, progress: progress,
		prompt: strings.TrimSpace(cfg.SystemPrompt), reasoning: plan.Reasoning, backoff: cfg.RetryBackoff, maxConsec: cfg.MaxConsecutiveFailures,
	}
	if r.prompt == "" {
		r.prompt = DefaultPrompt
	}
	if r.backoff <= 0 {
		r.backoff = 250 * time.Millisecond
	}
	if r.maxConsec <= 0 {
		r.maxConsec = 5
	}

	queue := make([]*work, len(plan.Candidates))
	for i, cand := range plan.Candidates {
		queue[i] = &work{cand: cand}
	}
	attempts := max(cfg.ItemAttempts, 1)
	for attempt := 1; attempt <= attempts && len(queue) > 0; attempt++ {
		var stopped bool
		before := len(queue)
		queue, stopped = r.pass(ctx, &res, queue, attempt == attempts)
		if stopped {
			break
		}
		// When a whole pass settles nothing, the cause is a setting, not bad luck.
		// A started write is still finished, because its text would lack the tag.
		if len(queue) == before && len(queue) > r.maxConsec {
			queue = slices.DeleteFunc(queue, func(w *work) bool {
				started := w.sent != nil && w.sent.partial
				if !started {
					res.fail(w)
				}
				return !started
			})
		}
	}
	res.Reasoning = r.reasoning
	for _, w := range queue {
		if w.failure == nil {
			res.Counts.Remaining++
			continue
		}
		res.fail(w)
	}
	return res
}

func (res *RunResult) fail(w *work) {
	res.Counts.Failed++
	res.Failures = append(res.Failures, *w.failure)
}

// pass attempts every queued item once and returns the unsettled ones.
func (r *runner) pass(ctx context.Context, res *RunResult, queue []*work, last bool) ([]*work, bool) {
	total := len(r.plan.Candidates)
	settled := total - len(queue)
	var retry []*work
	for i, w := range queue {
		if markContextStop(ctx, res) {
			return append(retry, queue[i:]...), true
		}
		got := r.attempt(ctx, w)
		if got.status == "interrupted" {
			markContextStop(ctx, res)
			return append(retry, queue[i:]...), true
		}
		ev := ProgressEvent{Done: settled + i + 1, Total: total, Item: w.cand.Item, Status: got.status}
		if got.err == nil {
			r.consecutive = 0
			countStatus(&res.Counts, got.status)
			r.progress(ev)
			continue
		}

		w.failure = &ItemFailure{ID: w.cand.Item.ID, Name: w.cand.Item.Name, Stage: got.stage, Message: got.err.Error()}
		ev.Failure = w.failure
		ev.Status = "failed"
		if final := got.stage == "image" || (w.description == "" && w.requests >= r.requestBudget()); final {
			res.fail(w)
		} else {
			retry = append(retry, w)
			if !last {
				ev.Status = "deferred"
			}
		}
		r.progress(ev)

		if !isServiceFailure(got.err) {
			if got.stage == "infer" {
				r.consecutive = 0
			}
			continue
		}
		r.consecutive++
		if i == len(queue)-1 && (last || len(retry) == 0) {
			continue
		}
		if err := r.recover(ctx, got.err); err != nil {
			if !markContextStop(ctx, res) {
				res.StoppedEarly = true
				res.StopReason = "service_failures"
				res.StopDetail = err.Error()
				var changed *LibraryChangedError
				if errors.As(err, &changed) {
					res.StopReason = "library_changed"
				}
			}
			return append(retry, queue[i+1:]...), true
		}
	}
	return retry, false
}

func markContextStop(ctx context.Context, res *RunResult) bool {
	switch {
	case ctx.Err() == nil:
		return false
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.StoppedEarly = true
		res.StopReason = "deadline"
	default:
		res.Interrupted = true
	}
	return true
}

func countStatus(counts *RunCounts, status string) {
	switch status {
	case "described":
		counts.Described++
	case "replaced":
		counts.Replaced++
	case "already_tagged":
		counts.AlreadyTagged++
	case "concurrent_edit":
		counts.ConcurrentEdit++
	}
}

// attempt describes and updates one item, reusing a description already generated.
func (r *runner) attempt(ctx context.Context, w *work) attemptResult {
	fail := func(stage string, err error) attemptResult {
		if ctx.Err() != nil {
			return attemptResult{status: "interrupted"}
		}
		return attemptResult{stage: stage, err: err}
	}
	item := w.cand.Item
	if w.description == "" {
		var switched error
		dataURL, err := loadImageWithRetries(ctx, r.plan.LibraryPath, item, r.cfg, func(ctx context.Context, id string) (string, error) {
			path, err := r.eagle.ThumbnailPath(ctx, id)
			// A preview from another library shows another image.
			switched = r.checkLibrary(ctx)
			return path, err
		}, r.backoff)
		if switched != nil {
			return fail("thumbnail", switched)
		}
		if err != nil {
			if isServiceFailure(err) {
				return fail("thumbnail", err)
			}
			return fail("image", err)
		}
		chat, err := r.infer(ctx, w, dataURL)
		if err != nil {
			return fail("infer", err)
		}
		w.description = chat.Description
	}

	status, stage, err := r.commit(ctx, w)
	if err != nil {
		return fail(stage, err)
	}
	return attemptResult{status: status}
}
