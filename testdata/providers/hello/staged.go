package hello

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
)

// stagePattern is what a dry run can say of a stage, whose name is random.
const stagePattern = ".ncly-stage-*"

// writeAndSearch is W_OK|X_OK of access(2): what a folder needs to take a new entry.
const writeAndSearch = 0x2 | 0x1

// staged models a handler whose worker writes into private staging. Cleanup
// takes a little time after Run returns, as removing a real staging tree does.
func staged(ctx context.Context, call provider.Call) contract.Outcome {
	// A dry run shares this preparation, so it refuses what the run refuses.
	count := 0
	if value := os.Getenv("CLEANUP_FILES"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return stageFailure(call)
		}
		count = parsed
	}
	if _, err := os.Stat(call.Args[0]); err != nil {
		return stageFailure(call)
	}
	// The stage is a new entry of the current folder, so the folder must accept one.
	if syscall.Access(".", writeAndSearch) != nil {
		return stageFailure(call)
	}
	// The stage gets a random name, so a dry run names its pattern. Cleanup leaves the two files.
	if call.Flags[contract.DryRunFlag.Name] == "true" {
		writes := []string{"cleanup.json", "cleanup.done"}
		_, _ = fmt.Fprintln(call.Stdout, call.Printer.T("hello.staged.plan", map[string]any{"Stage": stagePattern, "First": writes[0], "Second": writes[1]}))
		return contract.Outcome{Data: map[string]any{"stage": stagePattern, "writes": writes}}
	}
	stage, err := os.MkdirTemp(".", ".ncly-stage-")
	if err != nil {
		return stageFailure(call)
	}
	defer func() {
		started := time.Now()
		time.Sleep(100 * time.Millisecond)
		removing := time.Now()
		_ = os.RemoveAll(stage)
		stats, _ := json.Marshal(map[string]int64{
			"delete_ms": time.Since(removing).Milliseconds(), "cleanup_ms": time.Since(started).Milliseconds(),
		})
		_ = os.WriteFile("cleanup.json", stats, 0o600)
		_ = os.WriteFile("cleanup.done", []byte("done\n"), 0o600)
	}()
	for i := range count {
		if err := os.WriteFile(filepath.Join(stage, fmt.Sprintf("f%d", i)), nil, 0o600); err != nil {
			return stageFailure(call)
		}
	}
	_, err = runner.Run(ctx, runner.Program{
		Path: "/bin/sh", Args: []string{call.Args[0], stage}, Env: runner.Environ(os.Environ(), nil),
	})
	if err != nil {
		return stageFailure(call)
	}
	return contract.Outcome{Data: map[string]string{"stage": stage}}
}

func stageFailure(call provider.Call) contract.Outcome {
	return contract.Outcome{Errors: []contract.Problem{{
		Code:    contract.Runtime,
		Message: call.Printer.T("hello.program"), Hint: "ncly hello staged worker.sh",
	}}}
}
