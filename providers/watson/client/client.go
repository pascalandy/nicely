// Package client runs Watson behind typed requests, results, and errors.
//
// Watson asks questions, drops the offset of a time, and saves two files one after the other.
// So it only gets a private copy of the data folder. The client checks each change there before it replaces a file of the user.
package client

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs Watson through sdk/runner, because one call runs it several times after a single check.
type Client struct {
	Manifest []byte

	path string
}

// checked finds Watson, checks its version once, and keeps its path for every run of the call.
func (c Client) checked(ctx context.Context, call provider.Call) (Client, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: "watson", Manifest: c.Manifest})
	if problem != nil {
		return c, &WrapOutcomeError{Outcome: *problem}
	}
	c.path = found.Path
	return c, nil
}

// session is the private copy that one call works on.
type session struct {
	client Client
	dir    string
	before *snapshot
}

func (c Client) session(before *snapshot, silent bool) (*session, error) {
	dir, err := os.MkdirTemp("", "ncly-watson-")
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	s := &session{client: c, dir: dir, before: before}
	for _, name := range []string{"data", "tmp"} {
		if err == nil {
			err = os.Mkdir(filepath.Join(dir, name), 0o700)
		}
	}
	for name, raw := range before.raw {
		if name == configFile {
			raw = []byte(private(string(raw), silent))
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(s.data(), name), raw, 0o600)
		}
	}
	if err != nil {
		s.close()
		return nil, &RuntimeError{Err: err}
	}
	return s, nil
}

func (s *session) data() string { return filepath.Join(s.dir, "data") }

func (s *session) close() { _ = os.RemoveAll(s.dir) }

var (
	section  = regexp.MustCompile(`^\[([^]]+)\]`)
	question = regexp.MustCompile(`(?i)^\s*confirm_new_(project|tag)\s*[=:]`)
)

// private leaves out the backend of sync, which can hold a token. silent also turns off the questions about a new name.
func private(config string, silent bool) string {
	var kept strings.Builder
	secret := false
	for line := range strings.Lines(config) {
		if name := section.FindStringSubmatch(line); name != nil {
			secret = strings.EqualFold(name[1], "backend")
		}
		if !secret && (!silent || !question.MatchString(line)) {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

// run starts Watson on the private copy. An exit other than 0 gives an exitError.
func (s *session) run(ctx context.Context, env map[string]string, args ...string) (string, error) {
	all := map[string]string{
		"WATSON_DIR": s.data(), "TMPDIR": filepath.Join(s.dir, "tmp"), "HOME": s.dir,
		"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONPATH": "", "PYTHONHOME": "", "NO_COLOR": "1", "_WATSON_COMPLETE": "",
	}
	for key, value := range env {
		all[key] = value
	}
	stdout, stderr := runner.Capture{Limit: sizeLimit}, runner.Capture{Limit: 1_000_000}
	result, err := runner.Run(ctx, runner.Program{
		Path: s.client.path, Args: args, Stdout: &stdout, Stderr: &stderr, Env: runner.Environ(os.Environ(), all),
	})
	switch {
	case ctx.Err() != nil:
		return "", stopped(ctx)
	case err != nil:
		return "", &RuntimeError{Err: err}
	case stdout.Over():
		return "", errShape
	case result.Exit != 0:
		return "", &exitError{exit: result.Exit, stdout: string(stdout.Bytes()), stderr: string(stderr.Bytes())}
	}
	return string(stdout.Bytes()), nil
}

func stopped(ctx context.Context) error {
	return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
}
