// Package client runs dateadd behind typed requests, results, and errors.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program     = "dateadd"
	timeout     = time.Minute
	inputLimit  = 1_000_000
	lineLimit   = 10_000
	outputLimit = 32_000_000
	// zonedLimit bounds the lines of a call with a zone, which starts dateadd once per line.
	zonedLimit = 1_000
)

// Client runs dateadd through sdk/runner, because sdk/wrap gives a program no stdin.
type Client struct{ Manifest []byte }

// session is one call whose program and options passed their checks.
type session struct {
	ctx     context.Context
	path    string
	env     []string
	options Options
}

func (c Client) open(ctx context.Context, call provider.Call, o Options) (*session, error) {
	set := map[string]string{"LC_ALL": "C"}
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: set, Manifest: c.Manifest})
	if problem != nil {
		return nil, &OutcomeError{Outcome: *problem}
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	// LOCALE_FILE of the caller would replace the names of months and days.
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "LOCALE_FILE=") })
	s := &session{ctx: ctx, path: found.Path, env: runner.Environ(env, set), options: o}
	return s, s.checkLocales()
}

// run starts dateadd once. Exit 2 means that it moved a date that does not exist, such as February 30.
func (s *session) run(input string, args ...string) (output string, adjusted bool, err error) {
	work, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	stdout, stderr := runner.Capture{Limit: outputLimit}, runner.Capture{Limit: wrap.OutputLimit}
	ended, err := runner.Run(work, runner.Program{
		Path: s.path, Args: args, Env: s.env, Stdin: strings.NewReader(input), Stdout: &stdout, Stderr: &stderr,
	})
	switch {
	case s.ctx.Err() != nil:
		return "", false, &OutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(s.ctx))}}
	case err != nil:
		return "", false, &RuntimeError{Reason: err.Error()}
	case work.Err() != nil || ended.Signal != nil:
		return "", false, &RuntimeError{Reason: "timeout"}
	case stdout.Over():
		return "", false, &RuntimeError{Reason: "too much output"}
	case ended.Exit != 0 && ended.Exit != 2:
		return "", false, mapFailure(ended.Exit, stderr.Bytes(), s.options)
	case len(stderr.Bytes()) != 0:
		// The client sends only values that dateadd can read, so any message is a surprise.
		return "", false, &RuntimeError{Reason: "unexpected message"}
	}
	return string(stdout.Bytes()), ended.Exit == 2, nil
}

// lines sends one value per line, and expects one line for each.
func (s *session) lines(input []string, args ...string) (found []string, adjusted bool, err error) {
	if len(input) == 0 {
		return nil, false, nil
	}
	output, adjusted, err := s.run(strings.Join(input, "\n")+"\n", args...)
	if err != nil {
		return nil, false, err
	}
	trimmed, ended := strings.CutSuffix(output, "\n")
	if !ended {
		return nil, false, &RuntimeError{Reason: "malformed result"}
	}
	found = strings.Split(trimmed, "\n")
	if len(found) != len(input) {
		return nil, false, &RuntimeError{Reason: "unexpected number of lines"}
	}
	return found, adjusted, nil
}

// checkResult validates a single returned line from dateadd.
// Without an explicit --format, dateadd must print a complete valid ISO value matching the input's parts.
func (s *session) checkResult(result string, expected value) error {
	if result == "" {
		return &RuntimeError{Reason: "malformed result"}
	}
	if s.options.Format != "" {
		return nil
	}
	got, size, ok := readValue(result)
	if !ok || size != len(result) || got.date != expected.date || got.clock != expected.clock {
		return &RuntimeError{Reason: "malformed result"}
	}
	if s.options.zoned() && (got.at.Year() < firstZoned || got.at.Year() > lastZoned) {
		return refuse(CodeOutOfRange, result, 0)
	}
	return nil
}

// sums runs one sum per line. With a zone, each sum gets its own run.
// Otherwise, a date before the first change of the zone gives the later dates a wrong offset.
func (s *session) sums(input []string, expected []value, args func(line string) []string, together []string) (found []string, adjusted bool, err error) {
	if !s.options.zoned() {
		found, adjusted, err = s.lines(input, together...)
		if err != nil {
			return nil, false, err
		}
		for i, result := range found {
			if err := s.checkResult(result, expected[i]); err != nil {
				return nil, false, err
			}
		}
		return found, adjusted, nil
	}
	for i, line := range input {
		result, moved, err := s.single(args(line), expected[i])
		if err != nil {
			return nil, false, err
		}
		found, adjusted = append(found, result), adjusted || moved
	}
	return found, adjusted, nil
}

// single runs one sum whose values are arguments.
func (s *session) single(args []string, expected value) (result string, adjusted bool, err error) {
	if expected.leap && s.options.Zone != "" && s.options.Zone != "UTC" {
		return s.zonedLeap(args, expected.at)
	}
	if s.options.zoned() && s.options.Format != "" {
		// A custom format can hide the year after the output zone shifts the date.
		plain := *s
		plain.options.Format = ""
		raw := slices.DeleteFunc(slices.Clone(args), func(arg string) bool {
			return strings.HasPrefix(arg, "--format=") || strings.HasPrefix(arg, "--locale=")
		})
		if _, _, err := plain.single(raw, expected); err != nil {
			return "", false, err
		}
	}
	output, adjusted, err := s.run("", args...)
	if err != nil {
		return "", false, err
	}
	result, ended := strings.CutSuffix(output, "\n")
	if !ended || strings.Contains(result, "\n") {
		return "", false, &RuntimeError{Reason: "malformed result"}
	}
	if err := s.checkResult(result, expected); err != nil {
		return "", false, err
	}
	return result, adjusted, nil
}

// readText reads a text file whole. It refuses the bytes that dateadd would drop or that the client uses as marks.
func readText(path string) (string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return "", fileError(path, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fileError(path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, inputLimit+1))
	_ = f.Close()
	if err != nil {
		return "", &RuntimeError{Reason: "the input file is unreadable"}
	}
	text := string(data)
	foreign := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }
	loose := strings.Contains(strings.ReplaceAll(text, "\r\n", "\n"), "\r")
	if len(data) == 0 || len(data) > inputLimit || !utf8.Valid(data) || strings.ContainsFunc(text, foreign) || loose {
		return "", refuse(CodeInvalidText, path, 0)
	}
	return text, nil
}

// readLines returns the lines of a file without their ends.
func (o Options) readLines(path string) ([]string, error) {
	text, err := readText(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	if len(lines) > lineLimit || o.zoned() && len(lines) > zonedLimit {
		return nil, refuse(CodeInvalidText, path, 0)
	}
	return lines, nil
}

func fileError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(CodeFileNotFound, path, 0)
	case errors.Is(err, fs.ErrPermission):
		return refuse(CodePermissionDenied, path, 0)
	default:
		return usage("file", path)
	}
}

// dateadd rolls :60 into the next minute when changing zones. Convert the preceding
// second instead, then format the local leap second without a second conversion.
func (s *session) zonedLeap(args []string, before time.Time) (string, bool, error) {
	// Only the original input can report a clipped day. Its converted clock is unreliable.
	_, adjusted, err := s.run("", args...)
	if err != nil {
		return "", false, err
	}
	raw, _, err := s.run("", "--format=%FT%T%Z", "--zone="+s.options.Zone, "--", before.Format("2006-01-02T15:04:05"), "+0d")
	if err != nil {
		return "", false, err
	}
	local, err := time.Parse("2006-01-02T15:04:05-07:00\n", raw)
	if err != nil || !local.Equal(before) || local.Second() != 59 {
		return "", false, &RuntimeError{Reason: "cannot represent local leap second"}
	}
	if local.Year() < firstZoned || local.Year() > lastZoned {
		return "", false, refuse(CodeOutOfRange, local.Format(time.DateOnly), 0)
	}
	stamp := local.Format("2006-01-02T15:04:") + "60"
	if s.options.Format == "" {
		return stamp, adjusted, nil
	}
	format := outputSpecs.ReplaceAllStringFunc(s.options.Format, func(spec string) string {
		if spec == "%Z" {
			return local.Format("-07:00")
		}
		return spec
	})
	o := Options{Format: format, Locale: s.options.Locale}
	rendered, _, err := s.run("", append(o.writing(), "--", stamp, "+0d")...)
	if err != nil {
		return "", false, err
	}
	result, ended := strings.CutSuffix(rendered, "\n")
	if !ended || result == "" || strings.Contains(result, "\n") {
		return "", false, &RuntimeError{Reason: "malformed result"}
	}
	return result, adjusted, nil
}
