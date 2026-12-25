package client

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Miss is one misspelled word with all its suggestions.
// Column counts characters from 1. It is 0 when the text at that place differs from the word.
type Miss struct {
	Line, Column int
	Word         string
	Suggestions  []string
}

// Report is the answer of the pipe mode for one text.
type Report struct {
	Words, Correct int
	Misses         []Miss
	Lost           bool
	perLine        []int
}

// Check returns each misspelled word with its place and all its suggestions.
func (c Client) Check(ctx context.Context, call provider.Call, input string, o Options) (Report, error) {
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return Report{}, err
	}
	defer s.close()
	return s.check(ctx)
}

// check runs the pipe mode. Each line gets the prefix ^, so no line of the text acts as a pipe command.
func (s *session) check(ctx context.Context) (Report, error) {
	text := strings.Split(strings.TrimSuffix(string(s.text), "\n"), "\n")
	if len(s.text) == 0 {
		return Report{Misses: []Miss{}}, nil
	}
	piped := filepath.Join(s.dir, "piped"+filepath.Ext(s.file))
	if err := os.WriteFile(piped, []byte("^"+strings.Join(text, "\n^")+"\n"), 0o600); err != nil {
		return Report{}, &RuntimeError{Err: err}
	}
	ended, err := s.run(ctx, piped, "-a")
	if err != nil {
		return Report{}, err
	}
	report, err := parsePipe(string(ended.Stdout), text)
	report.Lost = s.Lost
	return report, err
}

var (
	near = regexp.MustCompile(`^& (\S+) ([0-9]+) ([0-9]+): (.+)$`)
	none = regexp.MustCompile(`^# (\S+) ([0-9]+)$`)
)

// parsePipe reads one block per line of the text. A blank line ends each block.
func parsePipe(output string, text []string) (Report, error) {
	report := Report{Misses: []Miss{}, perLine: make([]int, len(text))}
	header, body, _ := strings.Cut(output, "\n")
	if !strings.HasPrefix(header, "@(#) ") {
		return report, &RuntimeError{Err: fmt.Errorf("no header in the pipe output")}
	}
	line := 0
	for _, answer := range splitLines(body) {
		if answer == "" {
			line++
			continue
		}
		if line >= len(text) {
			return report, &RuntimeError{Err: fmt.Errorf("more answers than lines in the pipe output")}
		}
		report.Words++
		report.perLine[line]++
		if answer == "*" || answer == "-" || strings.HasPrefix(answer, "+ ") {
			report.Correct++
			continue
		}
		miss, err := parseMiss(answer)
		if err != nil {
			return report, err
		}
		miss.Line = line + 1
		miss.Column = column(text[line], miss.Word, miss.Column)
		miss.Word, miss.Suggestions = barePair(miss.Word, miss.Suggestions)
		report.Misses = append(report.Misses, miss)
	}
	if line != len(text) {
		return report, &RuntimeError{Err: fmt.Errorf("%d answers for %d lines", line, len(text))}
	}
	return report, nil
}

func parseMiss(answer string) (Miss, error) {
	if match := none.FindStringSubmatch(answer); match != nil {
		offset, err := strconv.Atoi(match[2])
		if err == nil {
			return Miss{Word: match[1], Column: offset, Suggestions: []string{}}, nil
		}
	}
	if match := near.FindStringSubmatch(answer); match != nil {
		suggestions := strings.Split(match[4], ", ")
		offset, err := strconv.Atoi(match[3])
		if err == nil && strconv.Itoa(len(suggestions)) == match[2] {
			return Miss{Word: match[1], Column: offset, Suggestions: suggestions}, nil
		}
	}
	return Miss{}, &RuntimeError{Err: fmt.Errorf("unexpected answer in the pipe output")}
}

// column turns the offset after the ^ prefix into a place in the line, and proves it against the text.
func column(line, word string, offset int) int {
	runes := []rune(line)
	end := offset - 1 + utf8.RuneCountInString(word)
	if offset < 1 || end > len(runes) || string(runes[offset-1:end]) != word {
		return 0
	}
	return offset
}

// Reading is one word with its stems or its morphological analyses.
type Reading struct {
	Word     string
	Readings []string
}

// Read returns the stems (-s) or the analyses (-m) of each word of the text.
func (c Client) Read(ctx context.Context, call provider.Call, input string, o Options, flag string) ([]Reading, bool, error) {
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return nil, false, err
	}
	defer s.close()
	lines, err := s.lines(ctx, flag)
	if err != nil {
		return nil, false, err
	}
	words, err := parseReadings(lines)
	return words, s.Lost, err
}

func parseReadings(lines []string) ([]Reading, error) {
	words := []Reading{}
	open := false
	for _, line := range lines {
		if line == "" {
			open = false
			continue
		}
		word, reading, _ := strings.Cut(line, " ")
		if !open {
			words = append(words, Reading{Word: word, Readings: []string{}})
			open = true
		}
		last := &words[len(words)-1]
		if word == "" || last.Word != word {
			return nil, &RuntimeError{Err: fmt.Errorf("two words in one block")}
		}
		if reading = strings.TrimSpace(reading); reading != "" {
			last.Readings = append(last.Readings, reading)
		}
	}
	if open {
		return nil, &RuntimeError{Err: fmt.Errorf("the last block has no end")}
	}
	return words, nil
}

// Decision is one word with the records of how hunspell decided it.
type Decision struct {
	Word    string
	Correct bool
	Records []string
}

// Trace returns how hunspell decided each word.
func (c Client) Trace(ctx context.Context, call provider.Call, input string, o Options) ([]Decision, bool, error) {
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return nil, false, err
	}
	defer s.close()
	lines, err := s.lines(ctx, "--trace")
	if err != nil {
		return nil, false, err
	}
	decisions, err := parseTrace(lines)
	return decisions, s.Lost, err
}

func parseTrace(lines []string) ([]Decision, error) {
	decisions := []Decision{}
	decided := true
	for _, line := range lines {
		if word, ok := strings.CutPrefix(line, `word "`); ok && decided {
			decisions = append(decisions, Decision{Word: strings.TrimSuffix(word, `"`), Records: []string{}})
			decided = false
			continue
		}
		record, indented := strings.CutPrefix(line, "  ")
		if decided || !indented {
			return nil, &RuntimeError{Err: fmt.Errorf("unexpected record of --trace")}
		}
		last := &decisions[len(decisions)-1]
		last.Records = append(last.Records, record)
		if result, ok := strings.CutPrefix(record, "result "); ok {
			last.Correct, decided = result == "correct", true
		}
	}
	if !decided {
		return nil, &RuntimeError{Err: fmt.Errorf("the last word has no result")}
	}
	return decisions, nil
}

const suffixPrefix = "Suffix Suggestions are "

// Suffixes returns the forms that the dictionary builds from one word with its suffixes.
func (c Client) Suffixes(ctx context.Context, call provider.Call, word string, o Options) ([]string, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return nil, err
	}
	if err := checkWord(word); err != nil {
		return nil, err
	}
	s, err := c.stage(ctx, call, word, []byte(word+"\n"), formats["text"], o)
	if err != nil {
		return nil, err
	}
	defer s.close()
	lines, err := s.lines(ctx, "-S")
	if err != nil {
		return nil, err
	}
	if s.Lost {
		return nil, &UsageError{Field: "encoding", Detail: "the dictionary encoding lacks a character of the word"}
	}
	forms := []string{}
	for _, line := range lines {
		form, ok := strings.CutPrefix(line, suffixPrefix)
		if !ok {
			return nil, &RuntimeError{Err: fmt.Errorf("unexpected line of -S")}
		}
		forms = append(forms, strings.Fields(form)...)
	}
	return forms, nil
}

// checkWord refuses text that is not one word, and the characters with a meaning in a personal dictionary.
func checkWord(word string) error {
	bad := word == "" || !utf8.ValidString(word) || strings.HasPrefix(word, "*") || strings.Contains(word, "/") ||
		bytes.ContainsFunc([]byte(word), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
	if bad {
		return &UsageError{Field: "word", Detail: "not one plain word: " + provider.Display(word)}
	}
	return nil
}
