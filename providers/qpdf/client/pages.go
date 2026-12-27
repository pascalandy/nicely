package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

type PageSource struct {
	File          string
	Range         string
	PasswordFile  string
	UseFlagSyntax bool
}

type PageSelectReq struct {
	Input   string
	Empty   bool
	Sources []PageSource
	Collate *string
	Output  string
	Common  CommonOpts
}

type PageSplitReq struct {
	NoOverwrite  bool
	Input        string
	Output       string
	PagesPerFile int
	Common       CommonOpts
}

type SplitResult struct {
	Files    []string
	Warnings []string
	Progress []string
}

type PageRotateReq struct {
	Input           string
	Output          string
	Rotations       []string
	FlattenRotation bool
	Common          CommonOpts
}

type OverlayReq struct {
	Input             string
	Output            string
	Stamp             string
	StampPasswordFile string
	From              string
	FromSpecified     bool
	To                string
	Repeat            string
	Common            CommonOpts
}

type SetLabelsReq struct {
	Input  string
	Output string
	Specs  []string
	Common CommonOpts
}

func (c *Client) PageSelect(ctx context.Context, req PageSelectReq) (WriteResult, error) {
	if len(req.Sources) == 0 {
		return WriteResult{}, missing("sources")
	}
	args := []string{"--pages"}
	for _, source := range req.Sources {
		var err error
		args, err = appendPageSource(args, source)
		if err != nil {
			return WriteResult{}, err
		}
	}
	args = append(args, "--")
	if req.Collate != nil {
		if *req.Collate == "" {
			args = append(args, "--collate")
		} else {
			args = valueArg(args, "collate", *req.Collate)
		}
	}
	return c.writePDF(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, writeOptions{empty: req.Empty}, args)
}

func appendPageSource(args []string, source PageSource) ([]string, error) {
	if source.File == "" {
		return nil, missing("file")
	}
	path := fileArg(source.File)
	if source.UseFlagSyntax {
		args = append(args, "--file="+path)
		args = valueArg(args, "range", source.Range)
	} else {
		args = append(args, path)
	}
	var err error
	args, err = passwordArg(args, "password", source.PasswordFile)
	if err != nil {
		return nil, err
	}
	if !source.UseFlagSyntax && source.Range != "" {
		if source.Range[0] == '-' || source.Range[0] == '@' {
			return nil, &UsageError{Name: "range", Reason: "a page range cannot start with a dash or at sign"}
		}
		args = append(args, source.Range)
	}
	return args, nil
}

func (c *Client) PageSplit(ctx context.Context, req PageSplitReq) (SplitResult, error) {
	if req.Input == "" {
		return SplitResult{}, missing("input")
	}
	if req.Output == "" {
		return SplitResult{}, missing("output")
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return SplitResult{}, err
	}
	if req.PagesPerFile < 0 {
		return SplitResult{}, nonNegativeError("split-pages")
	}
	split := "--split-pages"
	if req.PagesPerFile > 0 {
		split += "=" + strconv.Itoa(req.PagesPerFile)
	}
	common := req.Common
	common.Verbose = true
	set, err := newGeneratedSet(req.Input, req.Output, req.NoOverwrite)
	if err != nil {
		return SplitResult{}, err
	}
	defer platform.CleanupStage(ctx, set.dir)
	// QPDF interprets the first %d anywhere in the path. Hide a literal one in
	// the parent behind a private alias while keeping the files on their volume.
	dir := set.dir
	if strings.Contains(dir, "%d") {
		temp, err := os.MkdirTemp("", "ncly-split-")
		if err != nil {
			return SplitResult{}, err
		}
		defer platform.CleanupStage(ctx, temp)
		dir = filepath.Join(temp, "pages")
		if strings.Contains(dir, "%d") {
			return SplitResult{}, &RuntimeError{Reason: "temporary folder contains a page placeholder"}
		}
		if err := os.Symlink(set.dir, dir); err != nil {
			return SplitResult{}, err
		}
	}
	template := filepath.Join(dir, "page-%d.pdf")
	raw, warnings, err := c.invoke(ctx, common, req.Input, exitRules{}, largeOutput, fileArg(req.Input), split, fileArg(template))
	if err != nil {
		return SplitResult{}, err
	}
	files, err := set.publishPages(ctx, string(raw.stdout), template)
	if err != nil {
		return SplitResult{}, err
	}
	return SplitResult{Files: files, Warnings: warnings, Progress: writeProgress(req.Common, req.Output, raw.stdout)}, nil
}

func splitFiles(text, output string) ([]string, error) {
	prefix, suffix := splitTemplate(fileArg(output))
	originalPrefix, originalSuffix := splitTemplate(output)
	const marker = "\nqpdf: wrote file "
	var files []string
	text = "\n" + text
	for {
		_, rest, found := strings.Cut(text, marker)
		if !found {
			break
		}
		path, matchesPrefix := strings.CutPrefix(rest, prefix)
		pageRange, remaining, complete := strings.Cut(path, suffix+"\n")
		if !matchesPrefix || !complete || !splitRange(pageRange) {
			return nil, malformed("split output")
		}
		files = append(files, originalPrefix+pageRange+originalSuffix)
		text = "\n" + remaining
	}
	if len(files) == 0 {
		return nil, malformed("split output")
	}
	return files, nil
}

func splitTemplate(path string) (string, string) {
	dir, base := filepath.Split(path)
	if before, after, ok := strings.Cut(base, "%d"); ok {
		return dir + before, after
	}
	ext := filepath.Ext(path)
	if strings.ToLower(ext) == ".pdf" {
		return path[:len(path)-len(ext)] + "-", ext
	}
	return path + "-", ""
}

// MatchesSplitOutput reports whether name fits the numbered files qpdf writes for template.
func MatchesSplitOutput(template, name string) bool {
	prefix, suffix := splitTemplate(template)
	remainder, matchesPrefix := strings.CutPrefix(name, prefix)
	pageRange, matchesSuffix := strings.CutSuffix(remainder, suffix)
	return matchesPrefix && matchesSuffix && splitRange(pageRange)
}

// ListedSplit matches alternate spellings only when the folder resolves them to one file.
func ListedSplit(dir string) func(string, string) bool {
	return func(base, name string) bool {
		prefix, suffix := splitTemplate(base)
		return platform.MatchesGenerated(dir, name, prefix, suffix, func(candidate string) bool { return MatchesSplitOutput(base, candidate) })
	}
}

func splitRange(value string) bool {
	first, last, group := strings.Cut(value, "-")
	start, err := strconv.Atoi(first)
	if err != nil || start <= 0 || first[0] == '+' {
		return false
	}
	if !group {
		return true
	}
	end, err := strconv.Atoi(last)
	return err == nil && end >= start && last[0] != '+'
}

func (c *Client) PageRotate(ctx context.Context, req PageRotateReq) (WriteResult, error) {
	if len(req.Rotations) == 0 && !req.FlattenRotation {
		return WriteResult{}, missing("rotate")
	}
	var args []string
	for _, spec := range req.Rotations {
		if err := ValidateRotateSpec(spec); err != nil {
			return WriteResult{}, err
		}
		args = valueArg(args, "rotate", spec)
	}
	args = flag(args, "flatten-rotation", req.FlattenRotation)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, args...)
}

func (c *Client) PageOverlay(ctx context.Context, req OverlayReq) (WriteResult, error) {
	return c.overlay(ctx, req, "--overlay")
}

func (c *Client) PageUnderlay(ctx context.Context, req OverlayReq) (WriteResult, error) {
	return c.overlay(ctx, req, "--underlay")
}

func (c *Client) overlay(ctx context.Context, req OverlayReq, verb string) (WriteResult, error) {
	if req.Stamp == "" {
		return WriteResult{}, missing("stamp")
	}
	args, err := passwordArg([]string{verb, fileArg(req.Stamp)}, "password", req.StampPasswordFile)
	if err != nil {
		return WriteResult{}, err
	}
	if req.FromSpecified {
		args = append(args, "--from="+req.From)
	} else {
		args = valueArg(args, "from", req.From)
	}
	args = valueArg(args, "to", req.To)
	args = valueArg(args, "repeat", req.Repeat)
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

func (c *Client) SetPageLabels(ctx context.Context, req SetLabelsReq) (WriteResult, error) {
	if len(req.Specs) == 0 {
		return WriteResult{}, missing("page-labels")
	}
	if err := ValidatePageLabelOrder(req.Specs); err != nil {
		return WriteResult{}, err
	}
	args := []string{"--set-page-labels"}
	for _, spec := range req.Specs {
		if spec == "" || spec[0] == '-' || spec[0] == '@' {
			return WriteResult{}, &UsageError{Name: "page-labels", Reason: "invalid page label spec"}
		}
		args = append(args, spec)
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, append(args, "--")...)
}

// ValidatePageLabelOrder checks starts that can be compared without the document's page count.
func ValidatePageLabelOrder(specs []string) error {
	var previous, previousReverse int
	for _, spec := range specs {
		page, _, separated := strings.Cut(spec, ":")
		if !separated {
			continue
		}
		reversePage, reverse := strings.CutPrefix(page, "r")
		if page == "z" {
			reversePage, reverse = "1", true
		}
		start, err := strconv.Atoi(reversePage)
		if err != nil || start <= 0 {
			continue
		}
		if reverse {
			if previousReverse != 0 && start >= previousReverse {
				return &UsageError{Name: "spec", HintKey: "page_label_order"}
			}
			previousReverse = start
		} else {
			if start <= previous {
				return &UsageError{Name: "spec", HintKey: "page_label_order"}
			}
			previous = start
		}
	}
	return nil
}

func (c *Client) RemovePageLabels(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--remove-page-labels")
}
