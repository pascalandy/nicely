package batch

import (
	"context"
	"time"
)

// Recovery describes one wait before the services are checked again.
type Recovery struct {
	Attempt int
	Max     int
	Wait    time.Duration
	Detail  string
}

// LibraryChangedError reports that Eagle now serves another library than the planned one.
type LibraryChangedError struct{}

func (e *LibraryChangedError) Error() string {
	return "Eagle switched to another library; reopen the original one"
}

// maxRecoveryWait caps the doubling wait between two service checks.
const maxRecoveryWait = 5 * time.Minute

// recover waits until Eagle and LM Studio both answer. Each failed check counts
// as one more consecutive failure, and the limit ends the run.
func (r *runner) recover(ctx context.Context, cause error) error {
	for r.consecutive < r.maxConsec {
		wait := recoveryDelay(r.cfg.RecoveryWait, r.consecutive)
		r.progress(ProgressEvent{Status: "recovering", Recovery: &Recovery{
			Attempt: r.consecutive, Max: r.maxConsec, Wait: wait, Detail: cause.Error(),
		}})
		if err := sleepWithContext(ctx, wait); err != nil {
			return err
		}
		err := r.checkServices(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cause = err
		r.consecutive++
	}
	return cause
}

func recoveryDelay(base time.Duration, failures int) time.Duration {
	wait := base
	for range failures - 1 {
		if wait >= maxRecoveryWait {
			break
		}
		wait *= 2
	}
	return min(wait, max(base, maxRecoveryWait))
}

func (r *runner) checkServices(ctx context.Context) error {
	if err := r.checkLibrary(ctx); err != nil {
		return err
	}
	return r.checkModel(ctx)
}

// checkModel confirms the model and adopts the reasoning it now offers.
func (r *runner) checkModel(ctx context.Context) error {
	_, reasoning, err := r.lm.ValidateModel(ctx, r.cfg.Model, r.cfg.Reasoning, r.cfg.ReasoningExplicit)
	if err != nil {
		return err
	}
	r.reasoning = reasoning
	return nil
}

func (r *runner) checkLibrary(ctx context.Context) error {
	lib, err := r.eagle.LibraryInfo(ctx)
	if err != nil {
		return err
	}
	if lib.Path != r.plan.LibraryPath {
		return &LibraryChangedError{}
	}
	return nil
}
