package wrap

import (
	"context"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Exec runs p through Run and returns the program's Ended state or a pre-run/signal Outcome.
func Exec(ctx context.Context, call provider.Call, p Program) (Ended, *contract.Outcome) {
	var ended Ended
	var ran bool
	outcome := Run(ctx, call, p, func(e Ended) contract.Outcome {
		ended, ran = e, true
		return contract.Outcome{}
	})
	if !ran {
		return Ended{}, &outcome
	}
	return ended, nil
}

// StreamFile streams p's stdout directly into a private 0o600 stage file via Exec.
func StreamFile(ctx context.Context, call provider.Call, p Program, stagePath string) (Ended, *contract.Outcome, error) {
	f, err := os.OpenFile(stagePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return Ended{}, nil, err
	}
	p.Stdout = f
	ended, problem := Exec(ctx, call, p)
	closeErr := f.Close()
	if problem != nil {
		return Ended{}, problem, nil
	}
	return ended, nil, closeErr
}
