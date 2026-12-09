package cases

import (
	"bytes"
	"context"
	"io"
	"os/exec"
)

// replay repeats sdk/providerrepo/signoff_replay.go at b01764a0. The two
// writers of cmd share output and log, so go test wrote the buffer from two
// goroutines and panicked in CI (#564).
func replay(ctx context.Context, dir string, log io.Writer) ([]byte, error) {
	var output bytes.Buffer
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = io.MultiWriter(&output, log), io.MultiWriter(&output, log) // want `Stdout and Stderr reach output through two writers`
	err := cmd.Run()
	return output.Bytes(), err
}
