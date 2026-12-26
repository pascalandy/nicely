package client

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Request describes one search.
type Request struct {
	// verb is the last word of the command. Each method of Client sets its own.
	verb        string
	Pattern     string
	Paths       []string
	Also        []string
	PatternFile string
	Include     []string
	Exclude     []string
	// An empty number keeps the default of pdfgrep.
	MaxCount, Pages, Before, After             string
	Fixed, Perl, IgnoreCase, Recursive, Labels bool
}

const (
	numberLimit      = 1<<31 - 1
	contextLimit     = 10_000
	pageLimit        = 9_999_999
	patternFileLimit = 1 << 20
	// separator stands after a page. A label or a text that holds it too makes the line ambiguous, and the client refuses it.
	separator = "\x1f"
)

// verbArgs selects the job.
var verbArgs = map[string][]string{
	"search":  nil,
	"matches": {"-o"},
	"count":   {"-c"},
	"pages":   {"-p"},
	"files":   {"-l"},
	"without": {"-L"},
	"check":   {"-q"},
}

func whole(value string, low, high int) bool {
	n, err := strconv.Atoi(value)
	return err == nil && n >= low && n <= high && strconv.Itoa(n) == value
}

// context reports a call that asks for surrounding lines. Zero lines are none.
func (r Request) context() bool {
	return r.Before != "" && r.Before != "0" || r.After != "" && r.After != "0"
}

// args gives the arguments before the paths.
func (r Request) args() ([]string, error) {
	args := append([]string{"--color", "never", "--warn-empty", "--match-prefix-separator", separator, "-H", "-Z"}, verbArgs[r.verb]...)
	switch {
	case r.Labels:
		if r.Before != "" || r.After != "" {
			return nil, invalid("labels", "labels")
		}
		args = append(args, "--page-number=label")
	case r.verb == "search" || r.verb == "matches":
		args = append(args, "-n")
	}
	for _, number := range []struct {
		flag, value, hint string
		low, high         int
	}{
		{"-m", r.MaxCount, "max_count", 1, numberLimit},
		{"-B", r.Before, "context", 0, contextLimit},
		{"-A", r.After, "context", 0, contextLimit},
	} {
		if number.value == "" {
			continue
		}
		if !whole(number.value, number.low, number.high) {
			return nil, invalid(number.hint, "number", "Low", number.low, "High", number.high)
		}
		if number.hint != "context" || r.context() {
			args = append(args, number.flag, number.value)
		}
	}
	if r.Pages != "" {
		if !validPages(r.Pages) {
			return nil, invalid("pages", "pages")
		}
		args = append(args, "--page-range", r.Pages)
	}
	if r.Recursive {
		args = append(args, "-r")
	} else if len(r.Include)+len(r.Exclude) > 0 {
		return nil, invalid("recursive", "recursive")
	}
	for _, group := range []struct {
		flag  string
		globs []string
	}{{"--include=", r.Include}, {"--exclude=", r.Exclude}} {
		for _, glob := range group.globs {
			if glob == "" || strings.Contains(glob, "/") {
				return nil, invalid("glob", "glob")
			}
			args = append(args, group.flag+glob)
		}
	}
	patterns, err := r.patterns()
	return append(args, patterns...), err
}

func validPages(list string) bool {
	for part := range strings.SplitSeq(list, ",") {
		first, last, ranged := strings.Cut(part, "-")
		if !ranged {
			last = first
		}
		if !whole(first, 1, pageLimit) || !whole(last, 1, pageLimit) {
			return false
		}
		from, _ := strconv.Atoi(first)
		to, _ := strconv.Atoi(last)
		if from > to {
			return false
		}
	}
	return true
}

// patterns gives the flags of every pattern. An empty one would match everywhere.
func (r Request) patterns() ([]string, error) {
	list := append([]string{r.Pattern}, r.Also...)
	var stored []string
	if r.PatternFile != "" {
		var err error
		if stored, err = readPatterns(r.PatternFile); err != nil {
			return nil, err
		}
	}
	if r.Fixed {
		var split []string
		for _, text := range list {
			split = append(split, strings.Split(text, "\n")...)
		}
		list = split
	}
	for _, pattern := range list {
		if pattern == "" {
			return nil, invalid("pattern", "pattern")
		}
	}
	mode := []string{}
	if r.IgnoreCase {
		mode = append(mode, "-i")
	}
	file := []string{}
	if r.PatternFile != "" {
		file = []string{"-f", platform.FileArg(r.PatternFile)}
	}
	switch {
	case r.Fixed && r.IgnoreCase && !ascii(append(list, stored...)):
		// -i with -F leaves an accented letter as it is, so PCRE compares the quoted text.
		mode, file = append(mode, "-P"), nil
		list = append(list, stored...)
		for i, text := range list {
			list[i] = regexp.QuoteMeta(text)
		}
	case r.Fixed:
		mode = append(mode, "-F")
	case r.Perl:
		mode = append(mode, "-P")
	}
	args := mode
	for _, pattern := range list {
		args = append(args, "-e", pattern)
	}
	// pdfgrep ignores each pattern after a -f, so the file comes last.
	return append(args, file...), nil
}

func ascii(list []string) bool {
	for _, text := range list {
		for i := range len(text) {
			if text[i] >= utf8.RuneSelf {
				return false
			}
		}
	}
	return true
}

func readPatterns(path string) ([]string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, invalid("pattern_file", "given", "Text", err.Error())
	}
	if info, err := os.Stat(path); err != nil || info.Size() > patternFileLimit {
		return nil, invalid("pattern_file", "file_large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, invalid("pattern_file", "file_empty")
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for _, line := range lines {
		if line == "" || strings.ContainsAny(line, "\r\x00") {
			return nil, invalid("pattern_file", "file_line")
		}
	}
	return lines, nil
}
