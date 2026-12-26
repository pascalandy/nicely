// Package client runs VeraCrypt behind typed requests, results, and errors. It never opens or mounts a volume.
package client

import (
	"context"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "veracrypt"
	// MinVersion is the oldest release that the provider accepts, and the one that its live tests passed against.
	MinVersion = "1.26.31"
	// shortRun bounds each run whose length does not follow the size of a volume.
	shortRun = time.Minute
	passed   = "Self-tests of all algorithms passed"
)

// VersionRun bounds the check of the version, as sdk/wrap does for other programs.
var VersionRun = 10 * time.Second

var versionLine = regexp.MustCompile(`(?m)^VeraCrypt (\d+(?:\.\d+)*)`)

// Client runs the veracrypt that the manifest declares.
type Client struct{ Manifest []byte }

// environment keeps VeraCrypt in English, away from the preferences of the user, and without a window.
// VeraCrypt decodes the password with the locale, so the locale must be UTF-8.
func environment() map[string]string {
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	return map[string]string{
		"LC_ALL": locale, "LANGUAGE": "", "HOME": "/nonexistent", "XDG_CONFIG_HOME": "",
		"DISPLAY": "", "WAYLAND_DISPLAY": "",
	}
}

// arguments start with -t, because VeraCrypt opens a window without it.
func arguments(args ...string) []string {
	return append([]string{"-t", "--non-interactive"}, args...)
}

func (c Client) run(ctx context.Context, call provider.Call, input string, args ...string) (wrap.Ended, error) {
	return c.runFor(ctx, call, shortRun, input, args...)
}

func (c Client) runFor(ctx context.Context, call provider.Call, limit time.Duration, input string, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, wrap.Program{
		Name: program, Args: arguments(args...), Env: environment(), Timeout: limit, Manifest: c.Manifest, Input: input,
	})
	if problem != nil {
		return wrap.Ended{}, &OutcomeError{*problem}
	}
	return ended, nil
}

// ready finds veracrypt and checks its version. manifest.toml says why it gives no version.
func (c Client) ready(ctx context.Context, call provider.Call) (string, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: environment(), Manifest: c.Manifest})
	if problem != nil {
		return "", &OutcomeError{*problem}
	}
	ended, err := c.runFor(ctx, call, VersionRun, "", "--version")
	if err != nil {
		if ctx.Err() == nil {
			err = &VersionError{}
		}
		return "", err
	}
	match := versionLine.FindSubmatch(ended.Stdout)
	if ended.Exit != 0 || match == nil {
		return "", &VersionError{}
	}
	if version := string(match[1]); older(version, MinVersion) {
		return "", &VersionError{Found: version}
	}
	return found.Path, nil
}

func older(found, want string) bool {
	have, need := strings.Split(found, "."), strings.Split(want, ".")
	for i := range need {
		n := 0
		if i < len(have) {
			n, _ = strconv.Atoi(have[i])
		}
		if m, _ := strconv.Atoi(need[i]); n != m {
			return n < m
		}
	}
	return false
}

// feed runs veracrypt with one line on stdin. It uses sdk/runner, because sdk/wrap gives a program no stdin.
// The progress on stdout grows with the size of the volume, so it is dropped.
func (c Client) feed(ctx context.Context, path, line string, args ...string) error {
	stderr := runner.Capture{Limit: wrap.OutputLimit}
	result, err := runner.Run(ctx, runner.Program{
		Path: path, Args: arguments(args...), Env: runner.Environ(os.Environ(), environment()),
		Stdin: strings.NewReader(line + "\n"), Stderr: &stderr,
	})
	switch {
	case ctx.Err() != nil:
		return &OutcomeError{contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
	case err != nil:
		return &RuntimeError{err.Error()}
	case result.Exit != 0:
		return mapFailure(result.Exit, stderr.Bytes())
	}
	return nil
}

// Test runs the self-tests of the encryption, hash, and key derivation algorithms.
func (c Client) Test(ctx context.Context, call provider.Call) error {
	if _, err := c.ready(ctx, call); err != nil {
		return err
	}
	ended, err := c.run(ctx, call, "", "--test")
	switch {
	case err != nil:
		return err
	case ended.Exit != 0:
		return mapFailure(ended.Exit, ended.Stderr)
	case strings.TrimSpace(string(ended.Stdout)) != passed:
		return &RuntimeError{"unexpected answer of the self-test"}
	}
	return nil
}
