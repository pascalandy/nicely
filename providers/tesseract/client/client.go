// Package client wraps Tesseract OCR and its listings behind typed requests, errors, and safe file publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Format is one OCR output. Text needs no configfile, and the others name a tesseract config.
type Format string

const (
	FormatText Format = "txt"
	FormatHOCR Format = "hocr"
	FormatTSV  Format = "tsv"
	FormatALTO Format = "alto"
	FormatPDF  Format = "pdf"
)

// PSM values that yield text. Tesseract rejects 0 with exit 1, and 2 exits 0 with empty output.
var supportedPSM = func(n int) bool { return n == 1 || (n >= 3 && n <= 13) }

var (
	langPattern     = regexp.MustCompile(`^[A-Za-z0-9_]+(\+[A-Za-z0-9_]+)*$`)
	langNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// Client runs Tesseract through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// OCRRequest describes one OCR call or dry run.
type OCRRequest struct {
	Input  string
	Output string
	Format Format
	Lang   string
	PSM    int
	Force  bool
	DryRun bool
}

// OCRResult reports a completed or planned OCR run.
type OCRResult struct {
	Input        string
	Output       string
	Lang         string
	PSM          int
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

// LanguagesResult lists the installed traineddata.
type LanguagesResult struct {
	Languages []string
}

// ValidateOptions checks the language and page segmentation values before any call.
func ValidateOptions(lang string, psm int) error {
	if len(lang) > 64 || !langPattern.MatchString(lang) {
		return &UsageError{HintKey: "lang", Detail: "invalid language list"}
	}
	if !supportedPSM(psm) {
		return &UsageError{HintKey: "psm", Detail: "unsupported page segmentation mode"}
	}
	return nil
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name: "tesseract",
		Args: args,
		// An empty value removes the variable, so a user data path cannot change the OCR data.
		Env:      map[string]string{"LC_ALL": "C", "TESSDATA_PREFIX": ""},
		Stdout:   stdout,
		Manifest: c.Manifest,
		Input:    input,
	}
}

func (c Client) checkPrereq(ctx context.Context, call provider.Call) error {
	_, problem := wrap.Check(ctx, call, c.program("", nil, nil))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) execProgram(ctx context.Context, call provider.Call, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program("", args, nil))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// checkInput verifies a local regular input. It refuses .txt names, which tesseract reads as image lists.
func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return &FileNotFoundError{Path: path}
		case errors.Is(err, fs.ErrPermission):
			return &PermissionDeniedError{Path: path}
		default:
			return &UsageError{HintKey: "input", Detail: err.Error()}
		}
	}
	if strings.HasSuffix(strings.ToLower(path), ".txt") {
		return &UsageError{HintKey: "list_input", Detail: "input name ends in .txt"}
	}
	return nil
}

func checkWriteTarget(input, output string, force bool) (platform.FileOutput, bool, error) {
	if err := checkInput(input); err != nil {
		return platform.FileOutput{}, false, err
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", Detail: err.Error()}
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
	default:
		return &UsageError{HintKey: "output", Detail: err.Error()}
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

func isClientError(err error) bool {
	var wrapErr *WrapOutcomeError
	var notFound *FileNotFoundError
	var perm *PermissionDeniedError
	var invalid *InvalidImageError
	var language *LanguageUnavailableError
	var empty *EmptyOutputError
	var usage *UsageError
	var overwrite *OverwriteRequiredError
	var conflict *OutputConflictError
	var runtimeErr *RuntimeError
	return errors.As(err, &wrapErr) || errors.As(err, &notFound) || errors.As(err, &perm) ||
		errors.As(err, &invalid) || errors.As(err, &language) || errors.As(err, &empty) ||
		errors.As(err, &usage) || errors.As(err, &overwrite) || errors.As(err, &conflict) ||
		errors.As(err, &runtimeErr)
}

// stagedArg protects names that tesseract reads as a stream or as an option.
func stagedArg(path string) string {
	if path == "stdin" || path == "stdout" {
		return "./" + path
	}
	return platform.FileArg(path)
}

// ocrArgs places each option before the configfile, because tesseract reads anything after it as a config.
func ocrArgs(req OCRRequest) []string {
	args := []string{stagedArg(req.Input), "stdout", "-l", req.Lang, "--psm", strconv.Itoa(req.PSM)}
	if req.Format != FormatText {
		args = append(args, string(req.Format))
	}
	return args
}

func (c Client) runStream(ctx context.Context, call provider.Call, input string, args []string, stagePath string) error {
	res, problem, err := wrap.StreamFile(ctx, call, c.program(input, args, nil), stagePath)
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if res.Exit != 0 {
		return mapStderr(input, res.Stderr)
	}
	// Tesseract exits 0 when only part of the requested languages loads, so read stderr after the run too.
	if hasLanguageFailure(res.Stderr) {
		return &LanguageUnavailableError{}
	}
	return nil
}

// OCR validates the call, checks the destination, and publishes one OCR output via FileOutput.
func (c Client) OCR(ctx context.Context, call provider.Call, req OCRRequest) (OCRResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return OCRResult{}, err
	}
	if err := ValidateOptions(req.Lang, req.PSM); err != nil {
		return OCRResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return OCRResult{}, err
	}
	result := OCRResult{
		Input: req.Input, Output: req.Output, Lang: req.Lang, PSM: req.PSM,
		Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	args := ocrArgs(req)
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath); err != nil {
				return err
			}
			info, statErr := os.Stat(stagePath)
			if statErr != nil {
				return &RuntimeError{Err: statErr}
			}
			if info.Size() == 0 {
				return &EmptyOutputError{Path: req.Input}
			}
			return nil
		},
		func(r io.Reader) error {
			return verifyOutput(req.Format, r)
		},
	)
	if err != nil {
		if isClientError(err) {
			return OCRResult{}, err
		}
		return OCRResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// Languages lists the installed traineddata that tesseract finds.
func (c Client) Languages(ctx context.Context, call provider.Call) (LanguagesResult, error) {
	stdout, err := c.listing(ctx, call, "--list-langs")
	if err != nil {
		return LanguagesResult{}, err
	}
	return parseLanguages(stdout)
}

// Count returns how many rows of a diagnostic listing tesseract prints, such as --print-parameters.
func (c Client) Count(ctx context.Context, call provider.Call, option, header string, requireTab bool) (int, error) {
	stdout, err := c.listing(ctx, call, option)
	if err != nil {
		return 0, err
	}
	return parseRows(stdout, header, requireTab)
}

func (c Client) listing(ctx context.Context, call provider.Call, option string) ([]byte, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return nil, err
	}
	ended, err := c.execProgram(ctx, call, []string{option})
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, &RuntimeError{Err: fmt.Errorf("%s exited %d", option, ended.Exit)}
	}
	return ended.Stdout, nil
}

// verifyOutput reads the whole staged file, so a truncated result never reaches publication.
func verifyOutput(format Format, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	trimmed := bytes.TrimRight(data, " \r\n\t")
	ok := len(data) > 0
	switch format {
	case FormatHOCR:
		ok = ok && bytes.HasPrefix(data, []byte("<?xml")) && bytes.HasSuffix(trimmed, []byte("</html>"))
	case FormatALTO:
		ok = ok && bytes.HasPrefix(data, []byte("<?xml")) && bytes.HasSuffix(trimmed, []byte("</alto>"))
	case FormatTSV:
		ok = ok && bytes.HasPrefix(data, []byte("level\tpage_num")) && bytes.Contains(data, []byte("\n"))
	case FormatPDF:
		ok = ok && bytes.HasPrefix(data, []byte("%PDF-")) && bytes.HasSuffix(trimmed, []byte("%%EOF"))
	}
	if !ok {
		return &RuntimeError{Err: fmt.Errorf("truncated %s output", format)}
	}
	return nil
}
