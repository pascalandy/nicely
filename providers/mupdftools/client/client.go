// Package client runs mutool behind typed requests, typed errors, and safe publication.
package client

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

//go:embed scripts/*.js
var scripts embed.FS

const (
	// runTimeout bounds one run, under the 120 seconds that each test allows.
	runTimeout = 100 * time.Second
	// textLimit bounds the text that a reading command keeps, such as the objects of a large file.
	textLimit = 32_000_000
)

// Client runs mutool with the requirements of an embedded manifest.
type Client struct{ Manifest []byte }

// session holds what each run of one call shares.
type session struct {
	client Client
	ctx    context.Context
	call   provider.Call
	// repairs lets the clean job read a damaged PDF.
	repairs bool
}

func (s session) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "mutool", Args: args, Env: map[string]string{"LC_ALL": "C"},
		Manifest: s.client.Manifest, Input: input, Timeout: runTimeout, OutputLimit: textLimit,
	}
}

// open checks the program before any other work, in both modes.
func (c Client) open(ctx context.Context, call provider.Call) (session, error) {
	s := session{client: c, ctx: ctx, call: call}
	if _, problem := wrap.Check(ctx, call, s.program("", nil)); problem != nil {
		return s, &OutcomeError{*problem}
	}
	return s, nil
}

// exec runs mutool and returns how it ended, without judging the exit.
func (s session) exec(input string, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(s.ctx, s.call, s.program(input, args))
	if problem != nil {
		return ended, &OutcomeError{*problem}
	}
	return ended, nil
}

// run runs mutool. A known diagnostic decides first, because mutool can exit 0 after a failure.
func (s session) run(input string, args ...string) (wrap.Ended, error) {
	ended, err := s.exec(input, args...)
	if err != nil {
		return ended, err
	}
	return ended, s.judge(input, ended)
}

func (s session) judge(input string, ended wrap.Ended) error {
	// stdout can quote a document, so only a failed run and stderr can hold a diagnostic.
	if err := s.diagnose(input, string(ended.Stderr)); err != nil {
		return err
	}
	if ended.Exit != 0 && inputErrors.Match(ended.Stderr) {
		return &Error{CodeInputInvalid, input}
	}
	if ended.Exit != 0 {
		return &RuntimeError{fmt.Errorf("mutool exited with %d", ended.Exit)}
	}
	return nil
}

// script runs one embedded script and returns its end. The script stays in a private folder during the run.
func (s session) script(name, input string, args ...string) (wrap.Ended, error) {
	source, err := scripts.ReadFile("scripts/" + name)
	if err != nil {
		return wrap.Ended{}, &RuntimeError{err}
	}
	dir, err := os.MkdirTemp("", "ncly-mupdftools-")
	if err != nil {
		return wrap.Ended{}, &RuntimeError{err}
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, source, 0o600); err != nil {
		return wrap.Ended{}, &RuntimeError{err}
	}
	return s.exec(input, append([]string{"run", path}, args...)...)
}

// Document is what the probe reads from an input before a command runs.
type Document struct {
	Path      string `json:"-"`
	Locked    bool   `json:"locked"`
	PDF       bool   `json:"pdf"`
	Pages     int    `json:"pages"`
	Encrypted bool   `json:"encrypted"`
	Repaired  bool   `json:"repaired"`
}

// probe opens a document. A file that mutool cannot open is an invalid input, whatever the reason.
func (s session) probe(path string) (Document, error) {
	d := Document{Path: path}
	ended, err := s.script("probe.js", path, fileArg(path))
	if err != nil {
		return d, err
	}
	if ended.Exit != 0 {
		return d, &Error{CodeInputInvalid, path}
	}
	if err := json.Unmarshal(ended.Stdout, &d); err != nil {
		return d, &RuntimeError{fmt.Errorf("decode the probe: %w", err)}
	}
	if d.Repaired && !s.repairs {
		return d, &Error{CodeDamaged, path}
	}
	if !d.Locked && d.Pages < 1 {
		return d, &Error{CodeInputInvalid, path}
	}
	return d, nil
}

// readPDF checks and opens the input of a command that needs an unlocked PDF.
func (s session) readPDF(path string) (Document, error) {
	d, err := s.readDocument(path)
	if err == nil && !d.PDF {
		return d, &Error{CodeNotPDF, path}
	}
	return d, err
}

func (s session) readDocument(path string) (Document, error) {
	if err := checkFile(path); err != nil {
		return Document{}, err
	}
	if !intactJPEG(path) {
		return Document{}, &Error{CodeInputInvalid, path}
	}
	d, err := s.probe(path)
	if err == nil && d.Locked {
		return d, &Error{CodePasswordRequired, path}
	}
	return d, err
}

func checkFile(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &Error{CodeFileNotFound, path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{CodePermissionDenied, path}
	default:
		return &UsageError{"input", err.Error()}
	}
}

var pageLike = regexp.MustCompile(`^[0-9N,-]+$`)

// fileArg keeps mutool from reading a file name as an option or as a page range.
func fileArg(path string) string {
	if pageLike.MatchString(path) {
		return "./" + path
	}
	return platform.FileArg(path)
}
