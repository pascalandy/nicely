package client

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// job is one write of a file. Its options come before "-o".
type job struct {
	input string
	// also holds the other files that the call reads.
	also []string
	// args builds the options, with links for the paths that ExifTool would expand.
	args func(s scratch) ([]string, error)
	// strict refuses each warning about a tag or a value. Without it, the write counts them.
	strict bool
	// unchanged accepts an output with the same metadata as the input.
	unchanged bool
	// refusePDF stops a removal that a reader of the PDF could undo.
	refusePDF bool
	// verbose is set for an import, which hides its warnings without -v1.
	verbose bool
}

// write runs one job on a private link of the input, checks the result, and publishes it.
func (c Client) write(ctx context.Context, call provider.Call, j job, t Target) (Written, error) {
	if err := c.ready(ctx, call); err != nil {
		return Written{}, err
	}
	inputs := append([]string{j.input}, j.also...)
	for _, path := range inputs {
		if err := checkInput(path); err != nil {
			return Written{}, err
		}
	}
	if !sameKind(j.input, t.Output) {
		return Written{}, usage("output_extension", t.Output)
	}
	out, overwrite, err := checkOutput(t, inputs...)
	if err != nil {
		return Written{}, err
	}
	before, err := c.sign(ctx, call, j.input, j.input)
	if err != nil {
		return Written{}, err
	}
	if j.refusePDF && before.kind == "PDF" {
		return Written{}, &Error{Code: CodeUnsupportedFormat, Reason: "pdf_strip", Value: j.input}
	}
	result := Written{Output: t.Output, Overwrite: overwrite}
	if t.DryRun {
		return result, nil
	}
	result.Bytes, err = publish(t, out, j.input, func(stage string) error {
		ended, err := c.stage(ctx, call, j, stage, extension(j.input))
		if err != nil {
			return err
		}
		if result.Warnings, err = j.judge(ended); err != nil {
			return err
		}
		after, err := c.sign(ctx, call, j.input, stage)
		if err != nil || after != before {
			return runtimeError(j.input)
		}
		result.Verified = before.hash != ""
		return nil
	})
	return result, err
}

// stage writes the file of a job. The type of the output follows its extension.
func (c Client) stage(ctx context.Context, call provider.Call, j job, stage, ext string) (wrap.Ended, error) {
	s, done, err := newScratch()
	if err != nil {
		return wrap.Ended{}, err
	}
	defer done()
	folder, err := s.link("out", filepath.Dir(stage))
	if err != nil {
		return wrap.Ended{}, err
	}
	args, err := j.args(s)
	if err != nil {
		return wrap.Ended{}, err
	}
	args = append(args, "-o", folder+"/edited"+ext)
	if j.input != "" {
		link, err := s.link("in"+extension(j.input), j.input)
		if err != nil {
			return wrap.Ended{}, err
		}
		args = append(args, "--", link)
	}
	ended, err := c.exec(ctx, call, j.input, args...)
	if err == nil && ended.Exit != 0 {
		err = j.mapExit(ended)
	}
	if err == nil && os.Rename(filepath.Join(filepath.Dir(stage), "edited"+ext), stage) != nil {
		err = runtimeError(j.input)
	}
	return ended, err
}

func (j job) mapExit(ended wrap.Ended) error {
	if j.strict {
		if tag := tagWarning(string(ended.Stderr)); tag != "" {
			return tagInvalid(tag)
		}
	}
	return mapFailure(j.input, ended.Stderr)
}

// judge reads what a write reports on exit 0, because ExifTool also exits 0 after it ignored a tag.
func (j job) judge(ended wrap.Ended) (int, error) {
	stderr := string(ended.Stderr)
	warnings := strings.Count(stderr, "Warning:")
	if j.verbose {
		// A verbose import prints each refused value on a line of its own, without a mark.
		warnings = 0
		for line := range strings.Lines(stderr) {
			if line[0] != ' ' && line[0] != '\n' && !strings.Contains(line, "[minor]") {
				warnings++
			}
		}
	}
	if j.strict {
		for line := range strings.Lines(stderr) {
			if err := matchMessage(line, j.input); err != nil {
				return 0, err
			}
		}
		if tag := tagWarning(stderr); tag != "" {
			return 0, tagInvalid(tag)
		}
	}
	// ExifTool prints this count on stderr after an import, and on stdout otherwise.
	report := string(ended.Stdout) + stderr
	switch {
	case strings.Contains(report, "1 image files created"):
		return warnings, nil
	case !strings.Contains(report, "1 image files copied"):
		return 0, runtimeError(j.input)
	case !j.unchanged:
		return 0, &Error{Code: CodeNoChange, Reason: "no_change", Value: j.input}
	}
	return warnings, nil
}

// aboutInput finds the private link of the input at the end of a warning.
var aboutInput = regexp.MustCompile(` - /.*/in(\.\w+)?$`)

// tagWarning returns the first warning about a tag or a value. A warning about the
// file ends with its name, and the one about an empty copy gives an unchanged file.
func tagWarning(stderr string) string {
	for line := range strings.Lines(stderr) {
		text, ok := strings.CutPrefix(strings.TrimSpace(line), "Warning: ")
		if ok && !strings.HasPrefix(text, "[minor]") && !strings.HasPrefix(text, "No writable tags set") && !aboutInput.MatchString(text) {
			return text
		}
	}
	return ""
}

// sameKind refuses an output whose name promises another format than the input.
func sameKind(input, output string) bool {
	kind := func(path string) string {
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".jpeg":
			return ".jpg"
		case ".tiff":
			return ".tif"
		}
		return ext
	}
	return kind(input) == kind(output)
}

// signature identifies the content that a write must keep.
type signature struct{ kind, hash string }

func (c Client) sign(ctx context.Context, call provider.Call, input, path string) (signature, error) {
	files, err := c.Read(ctx, call, Query{Inputs: []string{path}, Tags: []string{"FileType", "ImageDataHash", "ExifTool:Error"}})
	if err != nil {
		return signature{}, err
	}
	if len(files) != 1 {
		return signature{}, runtimeError(input)
	}
	kind, _ := files[0].Tags["File:FileType"].(string)
	hash, _ := files[0].Tags["File:ImageDataHash"].(string)
	if kind == "" {
		return signature{}, invalidFile(input)
	}
	return signature{kind, hash}, nil
}
