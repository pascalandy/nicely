package client

import (
	"bytes"
	"context"
	"io"
	"slices"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/pdf"
	"github.com/pascalandy/nicely/sdk/provider"
)

// RewriteRequest describes one PDF rewrite or its dry run.
type RewriteRequest struct {
	Input    string
	Output   string
	Settings string
	Force    bool
	DryRun   bool
}

// RewriteResult reports a completed or planned PDF rewrite.
type RewriteResult struct {
	Input        string
	Output       string
	Settings     string
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

// ExtractRequest describes one text extraction or its dry run.
type ExtractRequest struct {
	Input  string
	Output string
	Force  bool
	DryRun bool
}

// ExtractResult reports a completed or planned text extraction.
type ExtractResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

// ValidateResult reports whether gs opens and renders a document without a diagnostic.
type ValidateResult struct {
	Input string
	Valid bool
}

// Rewrite writes a PDF with the chosen -dPDFSETTINGS preset via FileOutput.
func (c Client) Rewrite(ctx context.Context, call provider.Call, req RewriteRequest) (RewriteResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return RewriteResult{}, err
	}
	if err := checkSettings(req.Settings); err != nil {
		return RewriteResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return RewriteResult{}, err
	}
	result := RewriteResult{Input: req.Input, Output: req.Output, Settings: req.Settings, Overwrite: overwrite, DryRun: req.DryRun}
	if req.DryRun {
		return result, nil
	}
	base := slices.Concat(baseArgs, []string{"-sDEVICE=pdfwrite", "-dPDFSETTINGS=/" + req.Settings})
	written, err := out.Publish(
		func(stagePath string) error {
			args := slices.Concat(base, []string{"-sOutputFile=" + stagePath, gsFileArg(req.Input)})
			if err := c.runGS(ctx, call, req.Input, 0, args); err != nil {
				return err
			}
			return checkStaged(stagePath, req.Output, nil)
		},
		func(r io.Reader) error {
			data, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if err := pdf.Verify(data); err != nil {
				return &OutputInvalidError{Path: req.Output, Detail: err.Error()}
			}
			return nil
		},
	)
	if err != nil {
		if isClientError(err) {
			return RewriteResult{}, err
		}
		return RewriteResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// ExtractText writes the text of a document as UTF-8 via FileOutput. An empty text is a refusal.
func (c Client) ExtractText(ctx context.Context, call provider.Call, req ExtractRequest) (ExtractResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return ExtractResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return ExtractResult{}, err
	}
	result := ExtractResult{Input: req.Input, Output: req.Output, Overwrite: overwrite, DryRun: req.DryRun}
	if req.DryRun {
		return result, nil
	}
	args := slices.Concat(baseArgs, []string{"-sDEVICE=txtwrite"})
	written, err := out.Publish(
		func(stagePath string) error {
			argv := slices.Concat(args, []string{"-sOutputFile=" + stagePath, gsFileArg(req.Input)})
			if err := c.runGS(ctx, call, req.Input, 0, argv); err != nil {
				return err
			}
			return checkStaged(stagePath, req.Output, &EmptyOutputError{Path: req.Output})
		},
		func(r io.Reader) error {
			data, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if len(data) == 0 {
				return &EmptyOutputError{Path: req.Output}
			}
			if !utf8.Valid(data) {
				return &OutputInvalidError{Path: req.Output, Detail: "text is not valid UTF-8"}
			}
			if len(bytes.TrimSpace(data)) == 0 {
				return &EmptyOutputError{Path: req.Output}
			}
			if !bytes.HasSuffix(data, []byte("\r\n")) {
				return &OutputInvalidError{Path: req.Output, Detail: "text lacks CRLF line termination"}
			}
			return nil
		},
	)
	if err != nil {
		if isClientError(err) {
			return ExtractResult{}, err
		}
		return ExtractResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// Validate runs gs with the nullpage device, which writes nothing. A clean exit with no diagnostic is valid.
func (c Client) Validate(ctx context.Context, call provider.Call, input string) (ValidateResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return ValidateResult{}, err
	}
	if err := checkInput(input); err != nil {
		return ValidateResult{}, err
	}
	args := slices.Concat(baseArgs, []string{"-sDEVICE=nullpage", gsFileArg(input)})
	if err := c.runGS(ctx, call, input, 0, args); err != nil {
		return ValidateResult{}, err
	}
	return ValidateResult{Input: input, Valid: true}, nil
}
