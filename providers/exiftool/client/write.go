package client

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// job is one write of a file. Its options come before "-o".
type job struct {
	input string
	// also holds the other files that the call reads.
	also []string
	// source is one of them that must be a complete photo or video too.
	source string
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
	// noPosition requires an output without any GPS position.
	noPosition bool
	// wrapJXL accepts the container that ExifTool adds to a bare JPEG XL codestream.
	wrapJXL bool
}

// write runs one job on a private link of the input, checks the result, and publishes it.
func (c Client) write(ctx context.Context, call provider.Call, j job, t Target) (Written, error) {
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
	result := Written{Output: t.Output, Overwrite: overwrite}
	result.Bytes, err = publish(t, out, j.input, func(stage string) error {
		if j.source != "" {
			if _, err := c.whole(ctx, call, j.source); err != nil {
				return err
			}
		}
		before, err := c.whole(ctx, call, j.input)
		if err != nil {
			return err
		}
		if j.refusePDF && before.kind == "PDF" {
			return &Error{Code: CodeUnsupportedFormat, Reason: "pdf_strip", Value: j.input}
		}
		j.wrapJXL = before.codestream
		ended, err := c.stage(ctx, call, j, stage, extension(j.input))
		if err != nil {
			return err
		}
		if result.Warnings, err = j.judge(ended); err != nil {
			return err
		}
		after, err := c.sign(ctx, call, j.input, stage)
		if err != nil || after.kind != before.kind || after.hash != before.hash {
			return runtimeError(j.input)
		}
		if j.noPosition {
			if err := c.checkPosition(ctx, call, j.input, stage); err != nil {
				return err
			}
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
	if j.wrapJXL {
		// Without -m, the notice about the container is an error.
		args = append([]string{"-m"}, args...)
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
	// stagedreplace: The destination is the private stage that FileOutput will verify.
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
type signature struct {
	kind, hash string
	codestream bool
}

// damage finds the warnings about a file that is cut or broken. A minor one never counts,
// because cameras write small faults into complete files.
var damage = regexp.MustCompile(`(?i)format error|corrupted|truncated|past end of file|invalid xref|^error reading|invalid png chunk size|^bad crc|incorrect riff chunk size|^invalid atom size|^bad ifd0 directory`)

// brokenTable finds a wrong size in a segment that the pixels of a JPEG need. ExifTool calls
// it minor, as it does for the harmless bytes that some cameras leave after their notes.
var brokenTable = regexp.MustCompile(`(?i)skipped unknown \d+ bytes after jpeg (dqt|dht|sof|dri|sos)`)

// positionTags select each GPS position, also in XMP and in a video. Composite repeats the others.
var positionTags = []string{"*GPS*", "*LocationInformation*"}

// checkPosition refuses a result that still holds a position. ExifTool cannot remove the
// GPS track inside the data of a video.
func (c Client) checkPosition(ctx context.Context, call provider.Call, input, stage string) error {
	args, err := Query{Inputs: []string{stage}, Tags: positionTags, Embedded: true}.args("-j", "-G1")
	if err != nil {
		return err
	}
	files, err := c.records(ctx, call, input, args)
	if err != nil {
		return err
	}
	for _, file := range files {
		for key := range file.Tags {
			if !strings.HasPrefix(key, "Composite:") {
				return &Error{Code: CodePositionLeft, Reason: "position_left", Value: input}
			}
		}
	}
	return nil
}

// whole signs an input and refuses a damaged one. ExifTool copies a cut JPEG without a
// word, and only -validate reports it.
func (c Client) whole(ctx context.Context, call provider.Call, input string) (signature, error) {
	return c.sign(ctx, call, input, input, "-validate", "-Warning")
}

// sign reads "Name: value" lines. A tag can come twice, which JSON would hide.
func (c Client) sign(ctx context.Context, call provider.Call, input, path string, more ...string) (signature, error) {
	args := append([]string{"-a", "-S", "-FileType", "-ImageDataHash", "-Error"}, more...)
	ended, err := c.exec(ctx, call, input, append(args, "--", platform.FileArg(path))...)
	if err != nil {
		return signature{}, err
	}
	found := map[string]string{}
	for line := range strings.Lines(string(ended.Stdout)) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch {
		case name == "Error":
			if err := matchMessage(value, input); err != nil {
				return signature{}, err
			}
			return signature{}, runtimeError(input)
		case name == "Warning" && (brokenTable.MatchString(value) || !strings.HasPrefix(value, "[minor]") && damage.MatchString(value)):
			return signature{}, invalidFile(input)
		}
		found[name] = value
	}
	kind := found["FileType"]
	switch {
	case ended.Exit != 0:
		return signature{}, mapFailure(input, ended.Stderr)
	case kind == "":
		return signature{}, invalidFile(input)
	}
	// The first write of tags turns "WEBP (lossless)" into "Extended WEBP (lossless)", and
	// "JXL Codestream" into "JXL". The image stays the same.
	plain, _, _ := strings.Cut(strings.TrimPrefix(kind, "Extended "), " ")
	return signature{plain, found["ImageDataHash"], kind == "JXL Codestream"}, nil
}
