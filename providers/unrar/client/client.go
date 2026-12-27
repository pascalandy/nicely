package client

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "unrar"
	// outputLimit bounds a listing. An archive of 200 000 entries stays below it.
	outputLimit = 64_000_000
	// passwordLimit is the number of characters that unrar reads. It cuts a longer password.
	passwordLimit = 511
)

// Client runs the unrar that New checked.
type Client struct {
	entryBefore func() error
	before      *platform.OutputListing
	ctx         context.Context
	path        string
	env         []string
	password    string
	// secret is the password file, which no output may replace.
	secret string
}

type result struct {
	exit   int
	stdout []byte
	stderr string
}

// New checks the program, then reads the password file when the call names one.
func New(ctx context.Context, call provider.Call, manifest []byte) (*Client, error) {
	// The locale C would replace each letter outside ASCII with a question mark.
	// Without HOME, no .rarrc of the user can hide the version that the check reads.
	set := map[string]string{"LC_ALL": "C.UTF-8", "RARINISWITCHES": "", "HOME": ""}
	var before *platform.OutputListing
	if call.Path == "unrar extract" && len(call.Args) >= 2 && call.Flags["dry-run"] != "true" {
		before = platform.OutputTree(ctx, call.Args[1])
	}
	var entryBefore func() error
	if call.Path == "unrar entry" && len(call.Args) >= 3 {
		entryBefore = platform.WatchOutput(call.Args[2])
	}
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: set, Manifest: manifest})
	if problem != nil {
		return nil, &OutcomeError{Outcome: *problem}
	}
	c := &Client{ctx: ctx, entryBefore: entryBefore, before: before, path: found.Path, env: runner.Environ(os.Environ(), set)}
	file, given := call.Flags["password-file"]
	if !given {
		return c, nil
	}
	if err := checkInput(file); err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fail(CodePermissionDenied, file)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, passwordLimit*utf8.UTFMax+2))
	line, _, _ := bytes.Cut(data, []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	if err != nil || len(line) == 0 || !utf8.Valid(line) || utf8.RuneCount(line) > passwordLimit || bytes.IndexByte(line, 0) >= 0 {
		return nil, usage("password", file)
	}
	c.password, c.secret = string(line), file
	return c, nil
}

// run starts unrar once. It goes through sdk/runner, because sdk/wrap gives a program no stdin.
// The password goes to stdin, never to the arguments, where other processes could read it.
// Without a password, -p- turns the prompt off. -cfg- ignores .rarrc, and -@ takes a leading @ of a name as it is.
func (c *Client) run(out io.Writer, verb string, switches []string, archive string, rest ...string) (result, error) {
	var stdin io.Reader
	secret := "-p-"
	if c.password != "" {
		stdin, secret = strings.NewReader(c.password+"\n"), "-p"
	}
	args := append([]string{verb, "-cfg-", "-@", secret}, switches...)
	args = append(append(args, "--", platform.FileArg(archive)), rest...)
	stdout, stderr := runner.Capture{Limit: outputLimit}, runner.Capture{Limit: wrap.OutputLimit}
	if out == nil {
		out = &stdout
	}
	r, err := runner.Run(c.ctx, runner.Program{Path: c.path, Args: args, Env: c.env, Stdin: stdin, Stdout: out, Stderr: &stderr})
	switch {
	case c.ctx.Err() != nil:
		return result{}, &OutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(c.ctx))}}
	case err != nil:
		return result{}, broken(err.Error())
	case stdout.Over():
		return result{}, broken("unrar output over the limit")
	}
	return result{r.Exit, stdout.Bytes(), string(stderr.Bytes())}, nil
}

// Test decodes each file of the archive, the old versions too.
func (c *Client) Test(archive string) (Listing, error) {
	l, err := c.List(archive)
	if err != nil {
		return l, err
	}
	if len(l.Entries) == 0 {
		return l, fail(CodeEntryNotFound, "*")
	}
	if err := l.checkSizes(archive); err != nil {
		return l, err
	}
	r, err := c.run(nil, "t", []string{"-idq", "-ver"}, archive)
	if err == nil && r.exit != 0 {
		err = c.mapFailure(archive, r)
	}
	return l, err
}
