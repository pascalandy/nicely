package cases

import (
	"bytes"
	"io"
	"os/exec"
)

// loopLocalShared detects a shared buffer on a command created inside a loop.
func loopLocalShared(items []string, log io.Writer) error {
	var buf bytes.Buffer
	for _, item := range items {
		cmd := exec.Command(item)
		cmd.Stdout = &buf
		cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

// loopPreservesOuter keeps an unmutated outer stream across a loop.
func loopPreservesOuter(args []string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	for _, a := range args {
		cmd.Args = append(cmd.Args, a)
	}
	return cmd.Run()
}

// loopMutatedSafe clears a loop-mutated stream so overwritten values pass.
func loopMutatedSafe(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	for i := 0; i < 2; i++ {
		if i == 0 {
			cmd.Stderr = io.MultiWriter(&buf, log)
		} else {
			cmd.Stderr = log
		}
	}
	return cmd.Run()
}

// loopKeepsUnmutatedStdout keeps Stdout from before the loop while mutating
// only Stderr inside the loop.
func loopKeepsUnmutatedStdout(items []string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	for len(items) > 0 {
		cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
		return cmd.Run()
	}
	return nil
}

// selectExclusive sets Stdout and Stderr in separate select cases.
func selectExclusive(ch <-chan struct{}, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	select {
	case <-ch:
		cmd.Stdout = &buf
	default:
		cmd.Stderr = io.MultiWriter(&buf, log)
	}
	return cmd.Run()
}

func runHelper(c *exec.Cmd) error { return c.Run() }

// helperCallChecks passes a configured command to a child-taking helper.
func helperCallChecks(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	return runHelper(cmd)
}

func runAll(cmds ...*exec.Cmd) error {
	for _, c := range cmds {
		if err := c.Run(); err != nil {
			return err
		}
	}
	return nil
}

// variadicHelperChecks passes a command to a variadic child parameter.
func variadicHelperChecks(log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	return runAll(cmd)
}

// earlyReturnPreservesOuter keeps Stdout from before an early-returning if.
func earlyReturnPreservesOuter(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	if cond {
		return nil
	}
	cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	return cmd.Run()
}

// elseBranchBug catches a shared buffer executed inside an else branch.
func elseBranchBug(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	if cond {
		return nil
	} else {
		cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
		return cmd.Run()
	}
}

// bothBranchesReturn prevents fallthrough from inheriting either branch state.
func bothBranchesReturn(cond bool, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	if cond {
		cmd.Stdout = &buf
		return cmd.Run()
	} else {
		cmd.Stderr = io.MultiWriter(&buf, log)
		return cmd.Run()
	}
}

// switchDefaultOnlyFallsThrough preserves the only falling-through default
// branch when every other case returns.
func switchDefaultOnlyFallsThrough(mode string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	switch mode {
	case "a":
		return nil
	default:
		cmd.Stderr = io.MultiWriter(&buf, log) // want `Stdout and Stderr reach buf through two writers`
	}
	return cmd.Run()
}

// switchNoDefaultSafe avoids flagging when a switch without default only
// mutates one branch.
func switchNoDefaultSafe(mode string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	cmd.Stdout = &buf
	switch mode {
	case "a":
		cmd.Stderr = io.MultiWriter(&buf, log)
	}
	return cmd.Run()
}

// switchAllReturn returns from every branch, leaving no fallthrough state.
func switchAllReturn(mode string, log io.Writer) error {
	var buf bytes.Buffer
	cmd := exec.Command("true")
	switch mode {
	case "a":
		cmd.Stdout = &buf
		return cmd.Run()
	default:
		cmd.Stderr = io.MultiWriter(&buf, log)
		return cmd.Run()
	}
}

type holder struct {
	cmd *exec.Cmd
	sub struct{ buf, other bytes.Buffer }
}

// holderReset clears tracked field streams when the owning struct resets.
func holderReset(log io.Writer) error {
	var h holder
	h.cmd = exec.Command("true")
	h.cmd.Stdout = &h.sub.buf
	h = holder{cmd: exec.Command("true")}
	h.cmd.Stderr = io.MultiWriter(&h.sub.buf, log)
	return h.cmd.Run()
}

// deepSelectorShared detects two writers reaching a nested struct field, and
// accepts the same nested field or two distinct nested fields.
func deepSelectorShared(log io.Writer) error {
	var h holder
	cmd := exec.Command("true")
	cmd.Stdout = &h.sub.buf
	cmd.Stderr = &h.sub.buf
	if err := cmd.Run(); err != nil {
		return err
	}
	cmdApart := exec.Command("true")
	cmdApart.Stdout = &h.sub.buf
	cmdApart.Stderr = io.MultiWriter(&h.sub.other, log)
	if err := cmdApart.Run(); err != nil {
		return err
	}
	cmd2 := exec.Command("true")
	cmd2.Stdout = &h.sub.buf
	cmd2.Stderr = io.MultiWriter(&h.sub.buf, log) // want `Stdout and Stderr reach h.sub.buf through two writers`
	return cmd2.Run()
}
