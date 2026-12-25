package client

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "7z"
	// exitBreak is the exit of 7z at a password prompt that reads no answer.
	exitBreak = 255
	// outputLimit bounds a listing. An archive of 200 000 entries stays below it.
	outputLimit = 64_000_000
	// passwordLimit bounds the first line of a password file.
	passwordLimit = 1024
)

// Client runs the 7z that New checked.
type Client struct {
	ctx      context.Context
	path     string
	env      []string
	password string
}

// zipPassword reports whether 7z can use the password for a zip. It refuses any other one with E_INVALIDARG.
func (c *Client) zipPassword() bool {
	return len(c.password) <= 99 && !strings.ContainsFunc(c.password, func(r rune) bool { return r < ' ' || r > '~' })
}

// tidy drops the empty and the "." steps of a path, which mean nothing to the system.
// 7z reads "a//b" as "a/a/b", and stores "a/./b" without its folders. A last "." stays: it means the content of the folder.
func tidy(path string) string {
	steps := strings.Split(path, "/")
	last := len(steps) - 1
	kept := make([]string, 0, len(steps))
	for i, step := range steps {
		if i == last || step != "." && (step != "" || i == 0) {
			kept = append(kept, step)
		}
	}
	if clean := strings.Join(kept, "/"); clean != "" || path == "" {
		return clean
	}
	return "."
}

// operands returns the inputs as 7z reads them. A link stays in the path, because the archive stores that name.
func operands(paths []string) []string {
	clean := make([]string, 0, len(paths))
	for _, path := range paths {
		clean = append(clean, tidy(path))
	}
	return clean
}

// native returns the path of an archive, of a checksum file, or of a private file, as 7z must read it.
// 7z drops "link/.." as text, but the system follows the link first.
func native(path string) string {
	path = tidy(path)
	dir, name := filepath.Split(path)
	if slices.Contains(strings.Split(dir, "/"), "..") {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			path = filepath.Join(real, name)
		}
	}
	return platform.FileArg(path)
}

type result struct {
	exit   int
	stdout []byte
	stderr string
}

// New checks the program, then reads the password file when the call names one.
func New(ctx context.Context, call provider.Call, manifest []byte) (*Client, error) {
	set := map[string]string{"LC_ALL": "C"}
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: set, Manifest: manifest})
	if problem != nil {
		return nil, &OutcomeError{Outcome: *problem}
	}
	c := &Client{ctx: ctx, path: found.Path, env: runner.Environ(os.Environ(), set)}
	file, given := call.Flags["password-file"]
	if !given {
		return c, nil
	}
	if err := checkInput(file, false); err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fail(CodePermissionDenied, file)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, passwordLimit+2))
	line, _, _ := bytes.Cut(data, []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	if err != nil || len(line) == 0 || len(line) > passwordLimit || bytes.IndexByte(line, 0) >= 0 {
		return nil, usage("password", file)
	}
	c.password = string(line)
	return c, nil
}

// run starts 7z once. It goes through sdk/runner, because sdk/wrap gives a program no stdin.
// The password goes to stdin, never to the arguments, where other processes could read it.
// 7z asks again for each archive that it opens and each file that it writes, so stdin holds a few copies.
func (c *Client) run(out io.Writer, args ...string) (result, error) {
	var stdin io.Reader
	if c.password != "" {
		stdin = strings.NewReader(strings.Repeat(c.password+"\n", 4))
	}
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
		return result{}, broken("7z output over the limit")
	}
	return result{r.Exit, stdout.Bytes(), string(stderr.Bytes())}, nil
}

// must runs 7z and maps each exit other than 0. A warning is a failure too, because it means a skipped file.
func (c *Client) must(path string, args ...string) (result, error) {
	r, err := c.run(nil, args...)
	if err == nil && r.exit != 0 {
		err = mapFailure(path, r)
	}
	return r, err
}

// Counts is what 7z says about a set of files.
type Counts struct {
	Files, Folders, Bytes int64
	// Warnings is set when 7z reads the archive and still warns, such as about data after its end.
	Warnings bool
}

var (
	filesLine   = regexp.MustCompile(`(?m)^Files: (\d+)$`)
	foldersLine = regexp.MustCompile(`(?m)^Folders: (\d+)$`)
	sizeLine    = regexp.MustCompile(`(?m)^Size: +(\d+)$`)
	warnLine    = regexp.MustCompile(`(?m)^Archives with Warnings: \d+$`)
	addedLine   = regexp.MustCompile(`(?m)^Add new data to archive: (?:(\d+) folders?, )?(\d+) files?, (\d+) bytes`)
)

func number(re *regexp.Regexp, text []byte, absent int64) int64 {
	m := re.FindSubmatch(text)
	if m == nil {
		return absent
	}
	n, err := strconv.ParseInt(string(m[1]), 10, 64)
	if err != nil {
		return absent
	}
	return n
}

// Test decodes the whole archive. noHash keeps a checksum file from passing for an archive.
func (c *Client) Test(path string) (Counts, error) {
	r, err := c.must(path, "t", noHash, "-spd", "--", native(path))
	if err != nil {
		return Counts{}, err
	}
	return summary(r.stdout)
}

// summary reads the end of a test. 7z leaves out Files for a single file, and Folders for none.
func summary(text []byte) (Counts, error) {
	size := number(sizeLine, text, -1)
	if size < 0 || !bytes.Contains(text, []byte("\nEverything is Ok\n")) {
		return Counts{}, broken("7z test summary")
	}
	return Counts{Files: number(filesLine, text, 1), Folders: number(foldersLine, text, 0), Bytes: size, Warnings: warnLine.Match(text)}, nil
}

// added reads what 7z says that it wrote into an archive.
func added(text []byte) (Counts, error) {
	m := addedLine.FindSubmatch(text)
	if m == nil {
		return Counts{}, broken("7z add summary")
	}
	var n [3]int64
	for i, raw := range m[1:] {
		if len(raw) == 0 {
			continue
		}
		v, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return Counts{}, broken("7z add summary")
		}
		n[i] = v
	}
	return Counts{Folders: n[0], Files: n[1], Bytes: n[2]}, nil
}
