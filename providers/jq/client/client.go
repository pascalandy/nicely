// Package client wraps jq behind typed requests, errors, and safe file publication.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// runLimit stops a filter that never ends, such as repeat(1).
const runLimit = 10 * time.Minute

// Client runs jq through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// CheckResult reports the truth of the last value of a filter.
type CheckResult struct {
	Passed bool
	Count  int
}

// TestResult reports the summary of one jq test file.
type TestResult struct {
	Total, Succeeded, Malformed, Skipped int
}

// Passed reports whether every test of the file succeeded.
func (r TestResult) Passed() bool { return r.Succeeded == r.Total }

func (c Client) program(input string, args []string) wrap.Program {
	env := map[string]string{"JQ_COLORS": ""}
	// A file ~/.jq can redefine a builtin, so jq gets a home without one.
	if home := os.Getenv("HOME"); home != "" {
		if info, err := os.Stat(filepath.Join(home, ".jq")); err == nil && !info.IsDir() {
			env["HOME"] = os.DevNull
		}
	}
	return wrap.Program{Name: "jq", Args: args, Env: env, Timeout: runLimit, Manifest: c.Manifest, Input: input}
}

func (c Client) exec(ctx context.Context, call provider.Call, p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// prepare checks the program and every file, then returns the arguments of the run.
// A run and its dry run share it.
func (c Client) prepare(ctx context.Context, call provider.Call, req Request) ([]string, []variable, error) {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return nil, nil, &WrapOutcomeError{Outcome: *problem}
	}
	vars, err := req.variables()
	if err != nil {
		return nil, nil, err
	}
	args, err := req.args(vars)
	if err != nil {
		return nil, nil, err
	}
	for i, path := range req.files(vars) {
		last, err := checkFile(path)
		if err != nil {
			return nil, nil, err
		}
		if i+1 < len(req.Inputs) && joins(last) {
			return nil, nil, &InvalidInputError{Path: path, Detail: "the last value has no line break after it"}
		}
	}
	if len(req.Inputs) > 1 {
		// Two damaged files can join into one valid value, so each file must parse alone.
		for _, path := range req.Inputs {
			ended, err := c.exec(ctx, call, c.program(path, []string{"--", "empty", platform.FileArg(path)}))
			if err != nil {
				return nil, nil, err
			}
			if ended.Exit != 0 {
				return nil, nil, mapFailure(path, ended.Exit, ended.Stderr)
			}
		}
	}
	if req.Mode == Seq {
		if err := checkSeqFile(req.Inputs[0]); err != nil {
			return nil, nil, err
		}
	}
	return args, vars, nil
}

func firstInput(req Request) string {
	if len(req.Inputs) == 0 {
		return ""
	}
	return req.Inputs[0]
}

// ended maps the end of a filter run to a typed error.
func ended(req Request, vars []variable, end wrap.Ended) error {
	if end.Exit == 0 {
		if req.Mode == Seq && bytes.Contains(end.Stderr, []byte(seqWarning)) {
			return &InvalidInputError{Path: firstInput(req), Detail: detail(string(end.Stderr))}
		}
		return nil
	}
	path := firstInput(req)
	for _, v := range vars {
		if v.flag == "--slurpfile" && bytes.Contains(end.Stderr, []byte("--slurpfile "+v.name+" ")) {
			path = v.value
		}
	}
	return mapFailure(path, end.Exit, end.Stderr)
}

// Values runs a filter and returns each value that it gives, with its numbers unchanged.
func (c Client) Values(ctx context.Context, call provider.Call, req Request) ([]json.RawMessage, error) {
	args, vars, err := c.prepare(ctx, call, req)
	if err != nil {
		return nil, err
	}
	end, err := c.exec(ctx, call, c.program(firstInput(req), args))
	if err != nil {
		return nil, err
	}
	if err := ended(req, vars, end); err != nil {
		return nil, err
	}
	return decodeValues(end.Stdout)
}

func decodeValues(stdout []byte) ([]json.RawMessage, error) {
	values := []json.RawMessage{}
	if _, err := readValues(bytes.NewReader(stdout), func(v json.RawMessage) { values = append(values, v) }); err != nil {
		return nil, &RuntimeError{Err: err}
	}
	return values, nil
}

// Check runs a filter with -e, and answers from its last value.
// The exit and the last value must agree, because halt changes the exit of jq.
func (c Client) Check(ctx context.Context, call provider.Call, req Request) (CheckResult, error) {
	args, vars, err := c.prepare(ctx, call, req)
	if err != nil {
		return CheckResult{}, err
	}
	end, err := c.exec(ctx, call, c.program(firstInput(req), args))
	if err != nil {
		return CheckResult{}, err
	}
	if end.Exit != 0 && end.Exit != 1 && end.Exit != 4 {
		return CheckResult{}, ended(req, vars, end)
	}
	values, err := decodeValues(end.Stdout)
	if err != nil {
		return CheckResult{}, err
	}
	want, passed := 4, false
	if len(values) > 0 {
		last := string(values[len(values)-1])
		passed = last != "false" && last != "null"
		want = 1
		if passed {
			want = 0
		}
	}
	if end.Exit != want {
		return CheckResult{}, &FilterFailedError{Detail: "the filter halted before its end"}
	}
	return CheckResult{Passed: passed, Count: len(values)}, nil
}

// testSummary is the line that jq --run-tests prints after its tests (sources/jq-experiments.txt).
var testSummary = regexp.MustCompile(`(?m)^(\d+) of (\d+) tests passed \((\d+) malformed, (\d+) skipped\)$`)

// Test runs a jq test file. The exit of jq must agree with its summary.
func (c Client) Test(ctx context.Context, call provider.Call, path string) (TestResult, error) {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return TestResult{}, &WrapOutcomeError{Outcome: *problem}
	}
	if _, err := checkFile(path); err != nil {
		return TestResult{}, err
	}
	end, err := c.exec(ctx, call, c.program(path, []string{"--run-tests", platform.FileArg(path)}))
	if err != nil {
		return TestResult{}, err
	}
	found := testSummary.FindAllStringSubmatch(string(end.Stdout), -1)
	if len(found) != 1 || end.Exit != 0 && end.Exit != 1 {
		return TestResult{}, &RuntimeError{Err: errors.New("unexpected end of jq --run-tests")}
	}
	var n [4]int
	for i := range n {
		if n[i], err = strconv.Atoi(found[0][i+1]); err != nil {
			return TestResult{}, &RuntimeError{Err: err}
		}
	}
	res := TestResult{Succeeded: n[0], Total: n[1], Malformed: n[2], Skipped: n[3]}
	if res.Total == 0 {
		return TestResult{}, &InvalidInputError{Path: path, Detail: "the file holds no test"}
	}
	if res.Passed() != (end.Exit == 0) || res.Succeeded+res.Malformed+res.Skipped > res.Total {
		return TestResult{}, &RuntimeError{Err: errors.New("the exit and the summary of jq --run-tests differ")}
	}
	return res, nil
}

// readValues decodes a stream of JSON values to its end, and counts them.
// jq ends each value with a line break, so a stream without one was cut short.
func readValues(r io.Reader, each func(json.RawMessage)) (int64, error) {
	tail := &tailReader{r: r}
	dec := json.NewDecoder(tail)
	for count := int64(0); ; count++ {
		var v json.RawMessage
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			if count > 0 && tail.last != '\n' {
				return 0, errors.New("jq output ends without a line break")
			}
			return count, nil
		}
		if err != nil {
			return 0, fmt.Errorf("malformed jq output: %w", err)
		}
		if each != nil {
			each(v)
		}
	}
}

// tailReader keeps the last byte that it read.
type tailReader struct {
	r    io.Reader
	last byte
}

func (t *tailReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if n > 0 {
		t.last = p[n-1]
	}
	return n, err
}

// Line returns a JSON value as one safe line of human text.
func Line(v json.RawMessage) string {
	var b strings.Builder
	for _, c := range string(v) {
		if strconv.IsGraphic(c) {
			b.WriteRune(c)
			continue
		}
		quoted, err := json.Marshal(string(c))
		if text := strings.Trim(string(quoted), `"`); err == nil && strings.HasPrefix(text, `\u`) {
			b.WriteString(text)
			continue
		}
		b.WriteString(strings.Trim(strconv.QuoteToASCII(string(c)), `"`))
	}
	return b.String()
}
