// Package client runs qalc behind typed requests, results, and errors.
package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	outputLimit = 16_000_000
	ratesLimit  = 4_000_000
	// spareTime covers the start of qalc and the print of a result.
	spareTime = 10 * time.Second
	// DefaultTimeLimit is the time that one expression gets, in milliseconds.
	DefaultTimeLimit = 10_000
	maxTimeLimit     = 600_000
	maxPrecision     = 10_000
)

// decimals keeps 24.486 from the form 24 + 243/500.
const decimals = "fractions off"

// Client runs qalc through sdk/wrap.
type Client struct{ Manifest []byte }

// Options holds the flags of a calculation as the caller wrote them. An empty value keeps the default.
type Options struct {
	Base, InputBase, Precision, Approximation, Angle, TimeLimit string
}

func number(field, value string, low, high int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, &UsageError{Field: field, Detail: fmt.Sprintf("%s is not a whole number from %d to %d", provider.Display(value), low, high)}
	}
	return n, nil
}

func (o Options) timeLimit() (int, error) {
	if o.TimeLimit == "" {
		return DefaultTimeLimit, nil
	}
	return number("time_range", o.TimeLimit, 1, maxTimeLimit)
}

// settings returns the arguments that apply the options, except the time limit.
func (o Options) settings() ([]string, error) {
	var args []string
	if o.Base != "" {
		if _, err := number("base", o.Base, 2, 36); err != nil {
			return nil, err
		}
		// Without two's complement, a negative number keeps its sign.
		args = append(args, "-b", o.Base, "-s", "twos off")
	}
	if o.InputBase != "" {
		if _, err := number("base", o.InputBase, 2, 36); err != nil {
			return nil, err
		}
		args = append(args, "-s", "input base "+o.InputBase)
	}
	if o.Precision != "" {
		if _, err := number("precision", o.Precision, 1, maxPrecision); err != nil {
			return nil, err
		}
		args = append(args, "-s", "precision "+o.Precision)
	}
	for _, choice := range []struct {
		field, setting, value string
		values                []string
	}{
		{"approximation", "approximation", o.Approximation, []string{"auto", "exact", "approximate"}},
		{"angle", "angle unit", o.Angle, []string{"radians", "degrees", "gradians"}},
	} {
		if choice.value == "" {
			continue
		}
		known := false
		for _, value := range choice.values {
			known = known || value == choice.value
		}
		if !known {
			return nil, &UsageError{Field: choice.field, Detail: provider.Display(choice.value) + " is unknown"}
		}
		if choice.value != "auto" {
			args = append(args, "-s", choice.setting+" "+choice.value)
		}
	}
	if o.Approximation != "exact" {
		args = append(args, "-s", decimals)
	}
	return args, nil
}

// session is a private user folder, so no run reads or changes the state of the user.
type session struct {
	client Client
	call   provider.Call
	dir    string
	limit  time.Duration
}

func (s *session) close() { _ = os.RemoveAll(s.dir) }

func (c Client) program(dir string, args []string, limit time.Duration) wrap.Program {
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	return wrap.Program{
		Name: "qalc", Args: args, OutputLimit: outputLimit, Timeout: limit, Manifest: c.Manifest,
		Env: map[string]string{"LC_ALL": locale, "LANGUAGE": "", "QALCULATE_USER_DIR": dir},
	}
}

// open finds qalc, then makes the private folder with the exchange rates that the user downloaded.
func (c Client) open(ctx context.Context, call provider.Call, limit time.Duration) (*session, error) {
	if _, problem := wrap.Check(ctx, call, c.program(os.TempDir(), nil, 0)); problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	dir, err := os.MkdirTemp("", "ncly-qalculate-")
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	copyRates(dir)
	return &session{client: c, call: call, dir: dir, limit: limit}, nil
}

// run returns the stdout of one run. The flag +u8 keeps the signs in ASCII.
// The exit is no proof, because qalc exits 0 after some errors. So the caller reads the messages.
func (s *session) run(ctx context.Context, args ...string) (string, int, error) {
	ended, problem := wrap.Exec(ctx, s.call, s.client.program(s.dir, append([]string{"+u8"}, args...), s.limit))
	if problem != nil {
		return "", 0, &WrapOutcomeError{Outcome: *problem}
	}
	return string(ended.Stdout), ended.Exit, nil
}

func (s *session) write(name, text string) (string, error) {
	path := filepath.Join(s.dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", &RuntimeError{Err: err}
	}
	return path, nil
}

// userFolder is where qalc -e saves the exchange rates.
func userFolder() string {
	if dir := os.Getenv("QALCULATE_USER_DIR"); dir != "" {
		return dir
	}
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "qalculate")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "qalculate")
}

// copyRates skips a file that it cannot copy. qalc then uses the rates of its package and tells their age.
func copyRates(dir string) {
	from := userFolder()
	if from == "" {
		return
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name != "eurofxref-daily.xml" && filepath.Ext(name) != ".json" {
			continue
		}
		path := filepath.Join(from, name)
		info, err := os.Stat(path)
		if err != nil || info.Size() > ratesLimit || platform.CheckRegularInput(path) != nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || os.WriteFile(filepath.Join(dir, name), data, 0o600) != nil {
			continue
		}
		_ = os.Chtimes(filepath.Join(dir, name), info.ModTime(), info.ModTime())
	}
}

func lines(text string) []string { return strings.Split(strings.TrimRight(text, "\n"), "\n") }
