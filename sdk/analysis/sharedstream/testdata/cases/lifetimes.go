package cases

import (
	"bytes"
	"context"
	"io"
	"os/exec"

	"github.com/pascalandy/nicely/sdk/runner"
)

// twoSequentialCmds reuses one local variable for two distinct exec.Cmd
// lifetimes, so the first command's Stdout never pairs with the second's Stderr.
func twoSequentialCmds(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return err
	}
	cmd = exec.Command("true")
	cmd.Stderr = io.MultiWriter(&buf, log)
	return cmd.Run()
}

// twoBlockCmds declares two shadowed cmd variables in separate blocks.
func twoBlockCmds(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	if cond {
		cmd := exec.Command("true")
		cmd.Stdout = &buf
		return cmd.Run()
	}
	cmd := exec.Command("true")
	cmd.Stderr = io.MultiWriter(&buf, log)
	return cmd.Run()
}

// discardShared shares only io.Discard, which is safe for concurrent writes.
func discardShared() error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.MultiWriter(io.Discard, &buf)
	return cmd.Run()
}

// nilShared skips nil when checking shared destinations.
func nilShared() error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = nil
	cmd.Stderr = io.MultiWriter(nil, &buf)
	return cmd.Run()
}

// exclusiveIfElse sets Stdout in one branch and Stderr in the other.
func exclusiveIfElse(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	if cond {
		cmd.Stdout = &buf
	} else {
		cmd.Stderr = io.MultiWriter(&buf, log)
	}
	return cmd.Run()
}

// exclusiveEarlyReturn runs one command in the early-return branch and sets
// only Stderr on the fallthrough path.
func exclusiveEarlyReturn(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	if cond {
		cmd.Stdout = &buf
		return cmd.Run()
	}
	cmd.Stderr = io.MultiWriter(&buf, log)
	return cmd.Run()
}

// exclusiveSwitch sets Stdout and Stderr in distinct switch cases.
func exclusiveSwitch(mode string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	switch mode {
	case "out":
		cmd.Stdout = &buf
	case "err":
		cmd.Stderr = io.MultiWriter(&buf, log)
	}
	return cmd.Run()
}

// fixedBeforeRun overwrites a temporary shared stream before Run executes.
func fixedBeforeRun(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log)
	cmd.Stderr = log
	return cmd.Run()
}

// fixedBeforeRunInBranch fixes the stream before execution and skips running
// on the other path.
func fixedBeforeRunInBranch(safe bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log)
	if safe {
		cmd.Stderr = log
		return cmd.Run()
	}
	return nil
}

// programFixedBeforeRun fixes a runner.Program variable before runner.Run.
func programFixedBeforeRun(ctx context.Context, log io.Writer) error {
	var buf bytes.Buffer
	p := runner.Program{Path: "true", Stdout: &buf, Stderr: io.MultiWriter(&buf, log)}
	p.Stderr = log
	_, err := runner.Run(ctx, p)
	return err
}

// overwrittenBug runs a command with a shared buffer before later reassigning
// cmd and fixing Stderr on the second command.
func overwrittenBug(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	_ = cmd.Run()
	cmd = exec.Command("true")
	cmd.Stderr = log
	return cmd.Run()
}

// programFieldBug combines a composite literal Stdout with an assigned Stderr.
func programFieldBug(ctx context.Context, log io.Writer) error {
	var buf bytes.Buffer
	p := runner.Program{Path: "true", Stdout: &buf}
	p.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	_, err := runner.Run(ctx, p)
	return err
}

// returnedBug configures and returns a command with a shared buffer.
func returnedBug(log io.Writer) *exec.Cmd {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	return cmd
}

// branchPreservesShared keeps a shared buffer across an unrelated branch.
func branchPreservesShared(verbose bool, dir string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	if verbose {
		cmd.Dir = dir
	}
	return cmd.Run()
}

// Discard is a package-local writer, not io.Discard, so it gets no exemption.
var Discard io.Writer = &bytes.Buffer{}

func fakeDiscard() error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = Discard
	cmd.Stderr = io.MultiWriter(Discard, &buf) // want `Stdout and Stderr reach Discard through two writers`
	return cmd.Run()
}
