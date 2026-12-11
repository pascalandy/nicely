package client

import (
	"math"
	"net/url"
	"strconv"
	"strings"
)

// ExportOpts selects a single-file export mode and optional attributes.
type ExportOpts struct {
	Format string
	Attrs  []string
}

// LevelsOpts configures the auto-editor levels subcommand.
type LevelsOpts struct {
	Edit     string
	Timebase string
	Display  string
	NoCache  bool
}

// WhisperOpts configures the auto-editor whisper subcommand.
type WhisperOpts struct {
	Format     string
	Language   string
	SplitWords bool
	Translate  bool
	Queue      *float64
	Prompt     string
	Threads    *int
	Threshold  *float64
	Debug      bool
}

// URLOpts configures URL download flags for edit-url.
type URLOpts struct {
	YtDlpLocation string
	OutputFormat  string
}

// BuildExportSpec validates ExportOpts and formats EXPORT[:ATTRS].
func BuildExportSpec(o ExportOpts) (string, string, error) {
	ext, ok := ExportFormats[o.Format]
	if !ok {
		return "", "", &UsageError{Name: "format", HintKey: "export_format", Reason: "unsupported export format"}
	}
	if len(o.Attrs) == 0 {
		return o.Format, ext, nil
	}
	for _, attr := range o.Attrs {
		if err := rejectOptionPrefix("export-attr", attr); err != nil {
			return "", "", err
		}
		if strings.IndexByte(attr, ',') >= 0 {
			return "", "", &UsageError{Name: "export-attr", HintKey: "export_attr", Reason: "export attribute must not contain commas"}
		}
		key, val, found := strings.Cut(attr, "=")
		if !found || strings.TrimSpace(key) == "" || strings.TrimSpace(val) == "" {
			return "", "", &UsageError{Name: "export-attr", HintKey: "export_attr", Reason: "export attribute must be key=value"}
		}
	}
	return o.Format + ":" + strings.Join(o.Attrs, ","), ext, nil
}

// BuildLevelsArgs validates LevelsOpts and builds CLI args.
func BuildLevelsArgs(o LevelsOpts) ([]string, error) {
	if err := checkNoOptionPrefixes([][2]string{
		{"edit", o.Edit}, {"timebase", o.Timebase}, {"display", o.Display},
	}); err != nil {
		return nil, err
	}
	if o.Display != "" && o.Display != "float" && o.Display != "d16" {
		return nil, choiceError("display", "float", "d16")
	}
	if o.Timebase != "" {
		if err := validatePositiveRational("timebase", "positive", o.Timebase); err != nil {
			return nil, err
		}
	}
	var args []string
	args = pairArg(args, "--edit", o.Edit)
	args = pairArg(args, "--timebase", o.Timebase)
	args = pairArg(args, "--display", o.Display)
	args = boolArg(args, "--no-cache", o.NoCache)
	return args, nil
}

// BuildWhisperArgs validates WhisperOpts and builds CLI args.
func BuildWhisperArgs(o WhisperOpts) ([]string, error) {
	if err := checkNoOptionPrefixes([][2]string{
		{"format", o.Format}, {"language", o.Language}, {"prompt", o.Prompt},
	}); err != nil {
		return nil, err
	}
	if o.Format != "" && o.Format != "text" && o.Format != "srt" && o.Format != "json" {
		return nil, choiceError("format", "text", "srt", "json")
	}
	if o.Threads != nil && *o.Threads < 1 {
		return nil, &UsageError{Name: "threads", HintKey: "positive_int", Reason: "threads must be at least 1"}
	}
	if o.Queue != nil && (math.IsNaN(*o.Queue) || math.IsInf(*o.Queue, 0) || *o.Queue <= 0) {
		return nil, &UsageError{Name: "queue", HintKey: "positive", Reason: "queue must be greater than zero"}
	}
	if o.Threshold != nil && (math.IsNaN(*o.Threshold) || math.IsInf(*o.Threshold, 0) || *o.Threshold < 0 || *o.Threshold > 1) {
		return nil, &UsageError{Name: "threshold", HintKey: "threshold", Reason: "threshold must be between 0 and 1"}
	}
	var args []string
	args = boolArg(args, "--debug", o.Debug)
	args = boolArg(args, "--split-words", o.SplitWords)
	args = pairArg(args, "--language", o.Language)
	args = pairArg(args, "--format", o.Format)
	args = boolArg(args, "--translate", o.Translate)
	if o.Queue != nil {
		args = append(args, "--queue", strconv.FormatFloat(*o.Queue, 'f', -1, 64))
	}
	args = pairArg(args, "--prompt", o.Prompt)
	if o.Threads != nil {
		args = append(args, "--threads", strconv.Itoa(*o.Threads))
	}
	if o.Threshold != nil {
		args = append(args, "--threshold", strconv.FormatFloat(*o.Threshold, 'f', -1, 64))
	}
	return args, nil
}

// ValidateURL validates an http or https URL for edit-url.
func ValidateURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return &UsageError{Name: "url", HintKey: "url", Reason: "url must be an http or https URL"}
	}
	return nil
}

// ValidateDownloadTemplate ensures --output-format stays a single filename inside staging.
func ValidateDownloadTemplate(template string) error {
	if template == "" {
		return nil
	}
	if strings.IndexByte(template, '/') >= 0 || strings.IndexByte(template, '\\') >= 0 ||
		template == "." || template == ".." || template[0] == '-' {
		return &UsageError{Name: "output-format", HintKey: "output_format", Reason: "output-format must be a filename template without directory separators"}
	}
	return nil
}
