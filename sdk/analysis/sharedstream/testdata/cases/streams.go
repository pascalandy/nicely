package cases

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/pascalandy/nicely/sdk/runner"
)

// separate assigns the two fields in two statements. The direct writer
// shares its buffer with the other.
func separate(name string) error {
	var all strings.Builder
	cmd := exec.Command(name)
	cmd.Stdout = &all
	cmd.Stderr = io.MultiWriter(os.Stderr, &all) // want `Stdout and Stderr reach all through two writers`
	return cmd.Run()
}

// program shares a buffer between the writers of a runner.Program, whose
// runner also copies each stream in a goroutine.
func program(ctx context.Context, path string, log io.Writer) error {
	var both bytes.Buffer
	_, err := runner.Run(ctx, runner.Program{Path: path, Stdout: io.MultiWriter(&both, log), Stderr: io.MultiWriter(&both, os.Stderr)}) // want `Stdout and Stderr reach both through two writers`
	return err
}

// one gives both streams the same writer value, which os/exec copies in one
// goroutine.
func one(ctx context.Context, log io.Writer) ([]byte, error) {
	var output bytes.Buffer
	cmd := exec.CommandContext(ctx, "go", "test")
	both := io.MultiWriter(&output, log)
	cmd.Stdout, cmd.Stderr = both, both
	err := cmd.Run()
	return output.Bytes(), err
}

// address gives both streams the address of one writer, as
// sdk/runner/streams_test.go does.
func address(ctx context.Context, path string) (string, error) {
	var w strings.Builder
	_, err := runner.Run(ctx, runner.Program{Path: path, Stdout: &w, Stderr: &w})
	return w.String(), err
}

// files shares only an *os.File, which is safe for concurrent use, as
// sdk/providerrepo/signoff.go does with its log.
func files(name string, log *os.File) error {
	cmd := exec.Command(name)
	cmd.Stdout, cmd.Stderr = io.MultiWriter(os.Stdout, log), io.MultiWriter(os.Stderr, log)
	return cmd.Run()
}

// apart gives each stream its own buffer.
func apart(name string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(name)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}
