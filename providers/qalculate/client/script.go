package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	scriptLimit = 1_000_000
	lineLimit   = 1_000
	// marker ends each line of a script with the answer deletedNothing, and changes nothing.
	marker = "delete ncly_no_such_name"
)

// Step is one line of a script with its answer. Result is empty for a line that prints nothing.
type Step struct {
	Line  int
	Input string
	Answer
}

// wantsFractions finds a script that sets exact results or fractions itself.
var wantsFractions = regexp.MustCompile(`(?i)\b(exact|fractions?)\b`)

// refusedCommands serve only an interactive session or its saved state, or need the network.
var refusedCommands = []string{"clear", "delete", "exit", "exrates", "help", "history", "keep", "mode", "quit", "unkeep"}

// refusedSettings would change how the client reads the output, or touch the saved state.
var refusedSettings = []string{
	"autocalc", "calculate as you type", "clear history", "color", "completion", "ignore locale", "language", "max history",
	"prompt", "save config", "save definitions", "save mode", "sigint", "unicode", "uni", "update exchange rates", "upxrates",
	"vertical space", "vspace",
}

// refusedCommand returns the part of a line that the client refuses, or an empty text.
func refusedCommand(line string) string {
	words := strings.Fields(strings.ToLower(strings.TrimPrefix(line, "/")))
	if len(words) == 0 {
		return ""
	}
	// qalc reads set vertical_space as set vertical space.
	rest := strings.Join(strings.FieldsFunc(strings.Join(words[1:], " "), func(r rune) bool { return r == ' ' || r == '_' }), " ")
	switch first := words[0]; first {
	case "clear":
		if rest == "stack" {
			return ""
		}
		return first
	case "save", "store":
		if len(words) > 1 && (words[1] == "mode" || words[1] == "definitions") {
			return first + " " + words[1]
		}
	case "set":
		for _, setting := range refusedSettings {
			if rest == setting || strings.HasPrefix(rest, setting+" ") {
				return first + " " + setting
			}
		}
	default:
		if slices.Contains(refusedCommands, first) {
			return first
		}
	}
	return ""
}

func readScript(path string) ([]Step, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, inputError(path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	if info.Size() > scriptLimit {
		return nil, &UsageError{Field: "script", Detail: "the file is larger than 1 MB"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	if !utf8.Valid(data) || slices.Contains(data, 0) {
		return nil, &SubjectError{Code: CodeInvalidText, Subject: path}
	}
	var steps []Step
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := checkExpression(line, i+1); err != nil {
			return nil, err
		}
		if command := refusedCommand(line); command != "" {
			return nil, refuse(CodeCommandRefused, command, i+1)
		}
		steps = append(steps, Step{Line: i + 1, Input: line})
	}
	if len(steps) == 0 || len(steps) > lineLimit {
		return nil, &UsageError{Field: "script", Detail: "the file needs 1 to 1000 lines with an expression or a command"}
	}
	return steps, nil
}

func inputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &SubjectError{Code: CodeFileNotFound, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	default:
		return &UsageError{Field: "script", Detail: err.Error()}
	}
}

// Run evaluates the lines of a file in one session, and stops at the first line that fails.
func (c Client) Run(ctx context.Context, call provider.Call, path string, o Options) ([]Step, error) {
	limit, err := o.timeLimit()
	if err != nil {
		return nil, err
	}
	steps, err := readScript(path)
	if err != nil {
		return nil, err
	}
	s, err := c.open(ctx, call, time.Duration(limit*len(steps))*time.Millisecond+spareTime)
	if err != nil {
		return nil, err
	}
	defer s.close()
	text := shadows
	for _, step := range steps {
		text += step.Input + "\n" + marker + "\n"
	}
	script, err := s.write("script", text)
	if err != nil {
		return nil, err
	}
	args := []string{"-m", strconv.Itoa(limit), "-f", script}
	if !wantsFractions.MatchString(text) {
		args = append(args, "-s", decimals)
	}
	full, err := s.replies(ctx, steps, path, args...)
	if err != nil {
		return nil, err
	}
	terse, err := s.replies(ctx, steps, path, append([]string{"-t"}, args...)...)
	if err != nil {
		return nil, err
	}
	for i := range steps {
		steps[i].Answer = combine(full[i], terse[i], 10)
		steps[i].noteComma(steps[i].Input)
	}
	return steps, nil
}

// replies runs the script and returns the reply of each line.
func (s *session) replies(ctx context.Context, steps []Step, path string, args ...string) ([]reply, error) {
	output, exit, err := s.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	found, rest := splitReplies(output)
	for i, r := range found[:min(len(found), len(steps))] {
		step := steps[i]
		if first, _, _ := strings.Cut(r.text, "\n"); commandFailed(step.Input, first) {
			r.errors = append(r.errors, first)
		}
		if err := r.check(step.Input, step.Line); err != nil {
			return nil, err
		}
	}
	switch {
	case rest.aborted:
		return nil, timeLimit(path)
	case exit != 0 || len(found) != len(steps) || rest.text != "":
		return nil, drift("exit %d and %d answers for %d lines", exit, len(found), len(steps))
	}
	return found, nil
}

// splitReplies cuts the output at the markers. The rest is what follows the last marker.
func splitReplies(output string) ([]reply, reply) {
	var found []reply
	var block []string
	for _, line := range lines(output) {
		if line == deletedNothing {
			found = append(found, parseReply(strings.Join(block, "\n")))
			block = nil
			continue
		}
		block = append(block, line)
	}
	return found, parseReply(strings.Join(block, "\n"))
}
