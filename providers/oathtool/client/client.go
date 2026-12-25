// Package client runs oathtool behind typed requests, results, and errors.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	keyLimit = 64_000
	timeout  = time.Minute
)

// Client runs oathtool through sdk/wrap.
type Client struct{ Manifest []byte }

// OTP is one code and the counter that it belongs to.
type OTP struct {
	Counter int64
	Code    string
}

// Generated holds codes in a row. Clock is nil for HOTP.
type Generated struct {
	Codes []OTP
	Clock *Clock
}

// Matched tells where a code matched. Distance has no sign for TOTP, because oathtool prints none.
type Matched struct {
	Counter, Distance int64
	Clock             *Clock
}

func (c Client) program(args []string, input string) wrap.Program {
	return wrap.Program{
		Name: "oathtool", Args: args, Env: map[string]string{"LC_ALL": "C"},
		Timeout: timeout, Manifest: c.Manifest, Input: input,
	}
}

func (c Client) ready(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil, "")); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// checkKey refuses the files that oathtool reads as another key with exit 0.
// It uses only the first line, up to a NUL byte, and a blank line is a key of no byte.
func checkKey(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return fileError(path, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return fileError(path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, keyLimit+1))
	_ = f.Close()
	if err != nil {
		return &RuntimeError{Reason: "the key file is unreadable"}
	}
	first, rest, _ := bytes.Cut(data, []byte("\n"))
	if len(data) > keyLimit || bytes.IndexByte(data, 0) >= 0 || len(bytes.Trim(first, " \t\r=")) == 0 || len(bytes.TrimSpace(rest)) != 0 {
		return &KeyFileError{Code: CodeInvalidKey, Path: path}
	}
	return nil
}

func fileError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &KeyFileError{Code: CodeFileNotFound, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &KeyFileError{Code: CodePermissionDenied, Path: path}
	default:
		return &UsageError{Field: "key_file", Detail: provider.Display(path) + " is not a regular file"}
	}
}

// run passes the key as @FILE, so it never shows in the list of processes.
// The options come first, because POSIXLY_CORRECT ends them at the first operand.
func (c Client) run(ctx context.Context, call provider.Call, path string, base32 bool, window int64, options []string, code ...string) ([]string, error) {
	encoding := "--hex"
	if base32 {
		encoding = "--base32"
	}
	args := append(options, encoding, "--window="+strconv.FormatInt(window, 10), "--", "@"+path)
	args = append(args, code...)
	ended, problem := wrap.Exec(ctx, call, c.program(args, path))
	if problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return nil, mapFailure(ended.Exit, ended.Stderr, path, window)
	}
	return strings.Split(strings.TrimSuffix(string(ended.Stdout), "\n"), "\n"), nil
}

// GenerateHOTP gives the codes of a counter and of the counters after it.
func (c Client) GenerateHOTP(ctx context.Context, call provider.Call, path string, o Options) (Generated, error) {
	at, err := o.hotp()
	if err != nil {
		return Generated{}, err
	}
	return c.generate(ctx, call, path, o, at)
}

// GenerateTOTP gives the code of a time and of the time steps after it.
func (c Client) GenerateTOTP(ctx context.Context, call provider.Call, path string, o Options) (Generated, error) {
	at, err := o.totp(time.Now())
	if err != nil {
		return Generated{}, err
	}
	return c.generate(ctx, call, path, o, at)
}

func (c Client) generate(ctx context.Context, call provider.Call, path string, o Options, at position) (Generated, error) {
	count, err := number("count", o.Count, 1, 1, maxCount)
	if err != nil {
		return Generated{}, err
	}
	digits, err := number("digits", o.Digits, 6, 6, 8)
	if err != nil {
		return Generated{}, err
	}
	if at.counter > maxCounter-(count-1) {
		return Generated{}, &UsageError{Field: "last_counter", Detail: "the last counter is too large"}
	}
	if err := c.ready(ctx, call); err != nil {
		return Generated{}, err
	}
	if err := checkKey(path); err != nil {
		return Generated{}, err
	}
	lines, err := c.run(ctx, call, path, o.Base32, count-1, append(at.args, "--digits="+strconv.FormatInt(digits, 10)))
	if err != nil {
		return Generated{}, err
	}
	if int64(len(lines)) != count {
		return Generated{}, &RuntimeError{Reason: "unexpected number of codes"}
	}
	codes := make([]OTP, len(lines))
	for i, line := range lines {
		if int64(len(line)) != digits || !isDigits(line) {
			return Generated{}, &RuntimeError{Reason: "malformed code"}
		}
		codes[i] = OTP{Counter: at.counter + int64(i), Code: line}
	}
	return Generated{Codes: codes, Clock: at.clock}, nil
}

// CheckHOTP looks for a code at a counter and at the counters after it.
func (c Client) CheckHOTP(ctx context.Context, call provider.Call, path, code string, o Options) (Matched, error) {
	at, err := o.hotp()
	if err != nil {
		return Matched{}, err
	}
	return c.check(ctx, call, path, code, o, at)
}

// CheckTOTP looks for a code at a time and at the time steps before and after it.
func (c Client) CheckTOTP(ctx context.Context, call provider.Call, path, code string, o Options) (Matched, error) {
	at, err := o.totp(time.Now())
	if err != nil {
		return Matched{}, err
	}
	return c.check(ctx, call, path, code, o, at)
}

func (c Client) check(ctx context.Context, call provider.Call, path, code string, o Options, at position) (Matched, error) {
	if len(code) < 6 || len(code) > 8 || !isDigits(code) {
		return Matched{}, &UsageError{Field: "code", Detail: provider.Display(code) + " is not a code of 6 to 8 digits"}
	}
	window, err := number("window", o.Window, 0, 0, maxWindow)
	if err != nil {
		return Matched{}, err
	}
	if at.clock != nil && window > at.counter {
		return Matched{}, &UsageError{Field: "window_start", Detail: "the window begins before the start time"}
	}
	if at.counter > maxCounter-window-1 {
		return Matched{}, &UsageError{Field: "last_counter", Detail: "the last counter is too large"}
	}
	if err := c.ready(ctx, call); err != nil {
		return Matched{}, err
	}
	if err := checkKey(path); err != nil {
		return Matched{}, err
	}
	lines, err := c.run(ctx, call, path, o.Base32, window, at.args, code)
	if err != nil {
		return Matched{}, err
	}
	if len(lines) != 1 || !isDigits(lines[0]) {
		return Matched{}, &RuntimeError{Reason: "malformed distance"}
	}
	distance, err := strconv.ParseInt(lines[0], 10, 64)
	if err != nil || distance > window {
		return Matched{}, &RuntimeError{Reason: "malformed distance"}
	}
	return Matched{Counter: at.counter, Distance: distance, Clock: at.clock}, nil
}

func isDigits(text string) bool {
	return text != "" && strings.Trim(text, "0123456789") == ""
}
