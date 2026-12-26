// Package client runs gpsbabel on local files, and checks and publishes what it writes.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// timeout bounds each run of gpsbabel.
const timeout = 10 * time.Minute

// readTime bounds the first reading of the inputs, with one second more for each 200 kB.
// gpsbabel can loop without an end on a text that is not in the named format.
var readTime = 30 * time.Second

func readLimit(paths []string) time.Duration {
	limit := readTime
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			limit += time.Duration(info.Size()/200_000) * time.Second
		}
	}
	return min(limit, timeout)
}

// environment brings the messages of Qt back from the journal, and fixes the locale and the time zone.
var environment = map[string]string{"QT_FORCE_STDERR_LOGGING": "1", "LC_ALL": "C.UTF-8", "TZ": "UTC"}

// Client runs gpsbabel for one call.
type Client struct {
	Manifest []byte
	Call     provider.Call
	// Input is the file that the answer to a signal names.
	Input string
}

func (c Client) program(args []string) wrap.Program {
	return wrap.Program{Name: "gpsbabel", Args: args, Env: environment, Timeout: timeout, Manifest: c.Manifest, Input: c.Input}
}

// ready refuses a call without a usable gpsbabel.
func (c Client) ready(ctx context.Context) (string, error) {
	found, problem := wrap.Check(ctx, c.Call, c.program(nil))
	if problem != nil {
		return "", &OutcomeError{*problem}
	}
	return found.Path, nil
}

// work is the private folder of one call. Every run writes there, also in a dry run.
type work struct {
	dir string
	// limit bounds a run, when it is not zero.
	limit time.Duration
	// messages holds the notes that gpsbabel wrote during its last run.
	messages []string
}

func newWork() (*work, error) {
	dir, err := os.MkdirTemp("", "ncly-gpsbabel-")
	if err != nil {
		return nil, failed(err)
	}
	w := &work{dir: dir}
	if strings.Contains(dir, ",") {
		w.close()
		return nil, failed(errors.New("the path of the temporary folder holds a comma"))
	}
	return w, nil
}

func (w *work) close() { _ = os.RemoveAll(w.dir) }

func (w *work) path(name string) string { return filepath.Join(w.dir, name) }

// notes keeps the lines of stderr, without the private paths.
func (w *work) notes(stderr []byte) {
	w.messages = []string{}
	text := strings.ReplaceAll(strings.ToValidUTF8(string(stderr), "?"), w.dir+"/", "")
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			w.messages = append(w.messages, line)
		}
	}
}

func (w *work) detail() error { return fmt.Errorf("%.400s", strings.Join(w.messages, " ")) }

// run starts gpsbabel without a preferences file. An exit 1 with a message gets the code of the phase.
func (c Client) run(ctx context.Context, w *work, code contract.Code, path string, args ...string) error {
	program, start := c.program(append([]string{"-p", ""}, args...)), time.Now()
	if w.limit > 0 {
		program.Timeout = w.limit
	}
	ended, problem := wrap.Exec(ctx, c.Call, program)
	if problem != nil {
		if w.limit > 0 && ctx.Err() == nil && time.Since(start) >= w.limit {
			return &Refusal{Code: code, Path: path, Err: fmt.Errorf("gpsbabel did not finish in %s", w.limit)}
		}
		return &OutcomeError{*problem}
	}
	w.notes(ended.Stderr)
	switch {
	case ended.Exit == 0:
		return nil
	case ended.Exit == 1 && len(w.messages) > 0, w.limit > 0 && ended.Exit > 128:
		// A crash during the first reading comes from the input too.
		return &Refusal{Code: code, Path: path, Err: w.detail()}
	}
	return failed(fmt.Errorf("gpsbabel ended with exit %d: %w", ended.Exit, w.detail()))
}

// feed runs gpsbabel with a file on its standard input, which sdk/wrap cannot give.
func (c Client) feed(ctx context.Context, w *work, program, input string, args ...string) (int, error) {
	file, err := os.Open(input)
	if err != nil {
		return 0, failed(err)
	}
	defer func() { _ = file.Close() }()
	stderr := runner.Capture{Limit: wrap.OutputLimit}
	result, err := runner.Run(ctx, runner.Program{
		Path: program, Args: append([]string{"-p", ""}, args...), Env: runner.Environ(os.Environ(), environment),
		Stdin: file, Stdout: io.Discard, Stderr: &stderr, Limit: timeout,
	})
	if ctx.Err() != nil {
		// The check of a call that got a signal gives the outcome of that signal.
		if _, stopped := c.ready(ctx); stopped != nil {
			return 0, stopped
		}
		return 0, failed(ctx.Err())
	}
	if err != nil || result.TimedOut {
		return 0, failed(errors.Join(errors.New("gpsbabel did not finish"), err))
	}
	w.notes(stderr.Bytes())
	return result.Exit, nil
}
