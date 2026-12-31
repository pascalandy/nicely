package batch

import (
	"context"
	"errors"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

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

// requestBudget bounds the inference requests one run spends on one item.
func (r *runner) requestBudget() int {
	return max(r.cfg.ItemAttempts, r.cfg.Retries+1)
}

func (r *runner) infer(ctx context.Context, w *work, dataURL string) (client.ChatResult, error) {
	retries := min(r.cfg.Retries, r.requestBudget()-w.requests-1)
	var previous error
	return retryCall(ctx, retries, r.backoff, isRetryableInferErr, func() (client.ChatResult, error) {
		// A restart can change the model settings, or hide the model while it loads.
		// The earlier transient error then stands, so the run waits for the service.
		if previous != nil && r.checkModel(ctx) != nil {
			return client.ChatResult{}, previous
		}
		w.requests++
		callCtx := ctx
		cancel := func() {}
		if r.cfg.RequestTimeout > 0 {
			callCtx, cancel = context.WithTimeout(ctx, r.cfg.RequestTimeout)
		}
		defer cancel()
		res, err := r.lm.DescribeImage(callCtx, client.ChatRequest{
			Model:           r.cfg.Model,
			SystemPrompt:    r.prompt,
			UserPrompt:      DefaultUserMessage,
			DataURL:         dataURL,
			Reasoning:       r.reasoning,
			Temperature:     r.cfg.Temperature,
			MaxOutputTokens: r.cfg.MaxTokens,
		})
		previous = err
		return res, err
	})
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
	var changed *LibraryChangedError
	if errors.As(err, &changed) {
		return true
	}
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
