package client

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The own codes of the provider, as manifest.toml declares them.
const (
	CodePatternInvalid contract.Code = "RIPGREPALL_PATTERN_INVALID"
	CodePathInvalid    contract.Code = "RIPGREPALL_PATH_INVALID"
	CodeFileUnreadable contract.Code = "RIPGREPALL_FILE_UNREADABLE"
	WarnFilesSkipped   contract.Code = "RIPGREPALL_FILES_SKIPPED"
)

// WrapError carries an outcome of sdk/wrap, such as a missing program, a signal, or an answer that nobody can read.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the wrapped program did not finish" }

// PatternError reports a regular expression that ripgrep refuses.
type PatternError struct{ Detail string }

func (e *PatternError) Error() string { return e.Detail }

// PathError reports an input that is absent, closed, or neither a regular file nor a folder.
type PathError struct{ Path string }

func (e *PathError) Error() string { return "cannot search " + e.Path }

// UnreadableError reports the only file of a search when its text cannot be extracted.
type UnreadableError struct{ Skip }

func (e *UnreadableError) Error() string { return fmt.Sprintf("cannot read %s: %s", e.Path, e.Reason) }

// Skip is a file that a search did not read in full.
type Skip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

var (
	// skipLine starts what ripgrep says about one file (sources/damage.txt).
	skipLine = regexp.MustCompile(`^rg: (.+): (?:(preprocessor command failed): .*|(.*) \(os error \d+\))$`)
	step     = regexp.MustCompile(`^\d+: `)
	// frame matches the lines of ripgrep-all around the reason that an extractor gives.
	frame = regexp.MustCompile(`^(.* adapter: \w+|Error: .*|Caused by:|ExitStatus\(.*|subprocess: .*|adapting .* failed|run_adapter\(.*)$`)
)

// skips reads the errors about single files. The last line of a block, without its frame, says why. ok is false for any other error.
func skips(stderr string) (list []Skip, ok bool) {
	for text := range strings.Lines(stderr) {
		text = strings.TrimSpace(text)
		m := skipLine.FindStringSubmatch(text)
		switch {
		case m != nil:
			list = append(list, Skip{shown(m[1]), strings.TrimSpace(m[2] + m[3])})
		case text == "" || strings.Trim(text, "-") == "":
		case len(list) == 0 || strings.HasPrefix(text, "rg: "):
			return nil, false
		default:
			if reason := step.ReplaceAllString(text, ""); !frame.MatchString(reason) {
				list[len(list)-1].Reason = reason
			}
		}
	}
	return list, len(list) > 0
}

// cutVideo is what FFmpeg says about a Matroska file without its end. It still exits with 0 (sources/damage.txt).
var cutVideo = regexp.MustCompile(`File ended prematurely`)

// videoDamage gives the reason why FFmpeg could not copy each stream to the end, or nothing.
func videoDamage(exit int, stderr string) string {
	if cut := cutVideo.FindString(stderr); cut != "" {
		return cut
	}
	if exit == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	return "FFmpeg cannot read it: " + lines[len(lines)-1]
}

// replaced matches the marks that stand for bytes that are not UTF-8.
var replaced = regexp.MustCompile("\uFFFD+")

// shown writes a path as UTF-8. ripgrep and Go put a different number of marks, so one mark stands for a run.
func shown(path string) string {
	return replaced.ReplaceAllString(strings.ToValidUTF8(path, "\uFFFD"), "\uFFFD")
}
