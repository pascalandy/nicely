// Package client runs pdftk, and reads each result again with pdftk before its publication.
package client

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "pdftk"
	// reportLimit bounds a report. A document of 200 000 pages stays below it.
	reportLimit = 64_000_000
	// passwordLimit is the longest password that pdftk reads.
	passwordLimit = 32
)

// Client runs the pdftk that New checked.
type Client struct {
	ctx  context.Context
	path string
	env  []string
}

// New checks the program. The variables of Java could change a run or add lines to stderr.
// Java finds a file name outside ASCII only with a UTF-8 locale.
func New(ctx context.Context, call provider.Call, manifest []byte) (*Client, error) {
	set := map[string]string{"LC_ALL": "C.UTF-8", "JAVA_TOOL_OPTIONS": "", "_JAVA_OPTIONS": "", "JDK_JAVA_OPTIONS": ""}
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: set, Manifest: manifest})
	if problem != nil {
		return nil, &OutcomeError{Outcome: *problem}
	}
	return &Client{ctx: ctx, path: found.Path, env: runner.Environ(os.Environ(), set)}, nil
}

type result struct {
	exit   int
	stdout []byte
	stderr string
}

// restricted reports an input whose owner password pdftk did not get. pdftk still handles it, and drops its limits.
func (r result) restricted() bool { return strings.Contains(r.stderr, ownerNotice) }

// run starts pdftk once. It goes through sdk/runner, because sdk/wrap gives a program no stdin.
// Each word PROMPT of args takes the next of secrets, so no password shows in the arguments.
func (c *Client) run(secrets []string, args ...string) (result, error) {
	stdout, stderr := runner.Capture{Limit: reportLimit}, runner.Capture{Limit: wrap.OutputLimit}
	p := runner.Program{Path: c.path, Args: args, Env: c.env, Stdout: &stdout, Stderr: &stderr}
	if len(secrets) > 0 {
		read, write, err := os.Pipe()
		if err != nil {
			return result{}, broken("no pipe")
		}
		defer func() { _, _ = read.Close(), write.Close() }()
		p.Stdin, p.Stdout = read, &answers{to: write, secrets: secrets, copy: &stdout}
	}
	r, err := runner.Run(c.ctx, p)
	switch {
	case c.ctx.Err() != nil:
		return result{}, &OutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(c.ctx))}}
	case err != nil:
		return result{}, broken("pdftk did not start")
	case stdout.Over():
		return result{}, broken("the report is over the limit")
	}
	return result{r.Exit, stdout.Bytes(), string(stderr.Bytes())}, nil
}

// answers gives one password after each prompt. pdftk opens stdin again for each prompt,
// so a second password that comes too early is lost (intake.toml, the experiment with two PROMPT).
type answers struct {
	to      *os.File
	secrets []string
	copy    io.Writer
	text    []byte
}

const promptEnd = "maximum of 32 characters:"

func (a *answers) Write(p []byte) (int, error) {
	a.text = append(a.text, p...)
	for {
		_, rest, found := bytes.Cut(a.text, []byte(promptEnd))
		if !found {
			return a.copy.Write(p)
		}
		a.text = rest
		if len(a.secrets) == 0 {
			_ = a.to.Close()
			continue
		}
		// The pipe holds far more than one password, so this write never waits.
		_, _ = a.to.WriteString(a.secrets[0] + "\n")
		a.secrets = a.secrets[1:]
	}
}

// readPassword returns the first line of a file, checked against what pdftk reads.
func readPassword(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", usage("input", path)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, passwordLimit+3))
	line, _, _ := strings.Cut(string(data), "\n")
	line = strings.TrimSuffix(line, "\r")
	odd := strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' })
	if err != nil || line == "" || len(line) > passwordLimit || odd {
		return "", usage("password", path)
	}
	return line, nil
}

// local keeps pdftk from reading a relative path as a keyword, as stdin, or as a handle.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

// handle names the input number i as A to Z, then AA, AB, and so on.
func handle(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

func inputs(paths ...string) []string {
	args := make([]string, len(paths))
	for i, path := range paths {
		args[i] = handle(i) + "=" + local(path)
	}
	return args
}

func checkInputs(paths ...string) error {
	for _, path := range paths {
		if err := platform.CheckRegularInput(path); err != nil {
			return usage("input", path)
		}
	}
	return nil
}
