package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs Ghostscript operations through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

const (
	// DefaultResolution is the dots per inch of a render when the caller names none.
	DefaultResolution = 150
	// MaxResolution is the highest dots per inch that a render accepts.
	MaxResolution = 1200
	// runTimeout bounds one probe and one run, under the 120 seconds that each test allows.
	runTimeout = 100 * time.Second
)

// PDFSettings lists the presets that the user guide documents for -dPDFSETTINGS.
var PDFSettings = []string{"default", "screen", "ebook", "printer", "prepress"}

// baseArgs are the switches of every run: quiet, no pause or prompt, and PostScript safety mode.
var baseArgs = []string{"-q", "-dNOPAUSE", "-dBATCH", "-dSAFER"}

// program describes one gs run. Empty values remove Ghostscript env vars so shell settings cannot alter output.
func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "gs",
		Args: args,
		Env: map[string]string{
			"LC_ALL":      "C",
			"GS_OPTIONS":  "",
			"GS_DEVICE":   "",
			"GS_LIB":      "",
			"GS_FONTPATH": "",
		},
		Manifest: c.Manifest,
		Input:    input,
		Timeout:  runTimeout,
	}
}

// gsFileArg shields relative paths starting with '-' or '@' from Ghostscript switch and response-file parsing.
func gsFileArg(path string) string {
	if strings.HasPrefix(path, "@") {
		return "./" + path
	}
	return platform.FileArg(path)
}

func (c Client) checkPrereq(ctx context.Context, call provider.Call) error {
	_, problem := wrap.Check(ctx, call, c.program("", nil))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// runGS runs gs once. The diagnostics decide first, then the exit code.
func (c Client) runGS(ctx context.Context, call provider.Call, input string, page int, args []string) error {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	if err := mapOutput(input, page, ended.Stdout, ended.Stderr); err != nil {
		return err
	}
	if ended.Exit != 0 {
		return &RuntimeError{Err: fmt.Errorf("ghostscript exited with %d", ended.Exit)}
	}
	return nil
}

// checkInput requires a regular file that starts like a PDF or a PostScript document.
func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return &FileNotFoundError{Path: path}
		case errors.Is(err, fs.ErrPermission):
			return &PermissionDeniedError{Path: path}
		case errors.Is(err, fs.ErrInvalid):
			return &UsageError{HintKey: "input", MsgKey: "input_not_regular", Detail: err.Error()}
		default:
			return &UsageError{HintKey: "input", Detail: err.Error(), Outside: err}
		}
	}
	return checkDocumentHead(path)
}

// checkDocumentHead refuses a file that is neither PDF nor PostScript before gs runs. gs would read a
// non-PDF named .pdf as PostScript and fail with a stack error, so the content decides, not the name.
func checkDocumentHead(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return &PermissionDeniedError{Path: path}
		}
		return &RuntimeError{Err: err}
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 1024)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return &RuntimeError{Err: err}
	}
	head = head[:n]
	if bytes.HasPrefix(head, []byte("%!")) || bytes.Contains(head, []byte("%PDF-")) {
		return nil
	}
	return &InputInvalidError{Path: path}
}

// checkWriteTarget checks the input, the distinct paths, the page pattern, and the destination.
func checkWriteTarget(input, output string, force bool) (platform.FileOutput, bool, error) {
	if err := checkInput(input); err != nil {
		return platform.FileOutput{}, false, err
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", MsgKey: "same_path", Detail: err.Error()}
	}
	if strings.Contains(output, "%") {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", MsgKey: "output_percent", Detail: "Ghostscript reads % in an output name as a page pattern"}
	}
	out := platform.FileOutput{Path: output, Replace: force}
	if err := out.Check(); err != nil {
		return platform.FileOutput{}, false, mapCheckOutputError(output, err)
	}
	_, statErr := os.Lstat(output)
	overwrite := statErr == nil && force
	return out, overwrite, nil
}

func mapCheckOutputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	case errors.Is(err, fs.ErrNotExist):
		return &UsageError{HintKey: "output", MsgKey: "output_parent_missing", Detail: err.Error()}
	case errors.Is(err, fs.ErrInvalid):
		return &UsageError{HintKey: "output", MsgKey: "output_path_invalid", Detail: err.Error()}
	default:
		return &UsageError{HintKey: "output", Detail: err.Error(), Outside: err}
	}
}

func mapPublishError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return &RuntimeError{Err: err}
	}
}

// isClientError reports whether err already is a typed error of this package.
func isClientError(err error) bool {
	var typed clientError
	return errors.As(err, &typed)
}

// checkStaged requires the file that gs wrote to the private stage path to hold bytes. A missing or empty
// file gives empty when the caller names one, such as the empty-text refusal, and output-invalid otherwise.
func checkStaged(stagePath, output string, empty error) error {
	info, err := os.Stat(stagePath)
	if err == nil && info.Size() > 0 {
		return nil
	}
	if empty != nil {
		return empty
	}
	if err != nil {
		return &OutputInvalidError{Path: output, Detail: "ghostscript wrote no file"}
	}
	return &OutputInvalidError{Path: output, Detail: "ghostscript wrote an empty file"}
}

// checkRenderRange keeps a page and a resolution within the bounds that the manifest documents.
func checkRenderRange(page, resolution int) error {
	if page < 1 {
		return &UsageError{HintKey: "page", MsgKey: "invalid_page", Detail: "page must be at least 1"}
	}
	if resolution < 1 || resolution > MaxResolution {
		return &UsageError{HintKey: "resolution", MsgKey: "invalid_resolution", Detail: "resolution must be from 1 to 1200 dots per inch"}
	}
	return nil
}

// checkSettings accepts an empty value or one documented preset of -dPDFSETTINGS.
func checkSettings(settings string) error {
	for _, preset := range PDFSettings {
		if settings == preset {
			return nil
		}
	}
	return &UsageError{HintKey: "settings", MsgKey: "unknown_settings", Value: settings, Detail: "unknown PDF preset: " + settings}
}
