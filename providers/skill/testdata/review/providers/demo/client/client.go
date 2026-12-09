package client

import "os/exec"

func call(args []string) ([]byte, error) {
	cmd := exec.Command("demo", args...)
	if cmd.ProcessState.ExitCode() == 3 {
		return nil, nil
	}
	return cmd.Output()
}
