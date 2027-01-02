package client

import (
	"context"
	"os"
	"syscall"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The external provider handles one command per process. Both the probe
// and Duplicity inherit the open repository as their working directory.
// The local backend resolves file://. there without copying the volumes.
func (p Plan) restore(ctx context.Context, call provider.Call, program wrap.Program, cache, stage string) (ended wrap.Ended, bad *contract.Outcome, err error) {
	if err := p.checkRepository(); err != nil {
		return ended, nil, err
	}
	repo, err := os.OpenFile(p.Repository, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return ended, nil, ErrInvalid
	}
	defer func() { _ = repo.Close() }()
	info, err := repo.Stat()
	if err != nil || !platform.Unchanged(p.repoBefore["."], info) {
		return ended, nil, ErrInvalid
	}
	cwd, err := os.Open(".")
	if err != nil {
		return ended, nil, err
	}
	defer func() { _ = cwd.Close() }()
	if err := repo.Chdir(); err != nil {
		return ended, nil, err
	}
	defer func() {
		if restoreErr := cwd.Chdir(); restoreErr != nil {
			err = restoreErr
		}
	}()
	p.Repository = "."
	program.Args = p.arguments(cache, stage)
	ended, bad = wrap.Exec(ctx, call, program)
	return ended, bad, nil
}
