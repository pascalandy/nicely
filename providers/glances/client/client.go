package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The bounds of the options. DefaultInterval is the one of glances.
const (
	DefaultInterval = 2
	MaxInterval     = 3600
	DefaultCycles   = 4
	// MinCycles is the first number of cycles that writes a row.
	MinCycles  = 3
	MaxRepeats = 10_000

	outputLimit   = 64_000_000
	templateLimit = 1_000_000
	// startup is the time that a run gets beside its refreshes.
	startup = 60 * time.Second
)

// Client runs glances through sdk/wrap.
type Client struct {
	Manifest []byte
}

// session is one run of glances in a private folder.
type session struct {
	Client
	call provider.Call
	dir  string
}

func (c Client) program(args []string, env map[string]string, timeout time.Duration) wrap.Program {
	return wrap.Program{Name: "glances", Args: args, Env: env, Manifest: c.Manifest, OutputLimit: outputLimit, Timeout: timeout}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil, nil, 0)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// open makes the private folder of a run. The caller closes the session.
func (c Client) open(call provider.Call) (session, error) {
	dir, err := os.MkdirTemp("", "ncly-glances-")
	if err != nil {
		return session{}, runtimeError()
	}
	s := session{Client: c, call: call, dir: dir}
	if os.Mkdir(filepath.Join(dir, "cache"), 0o700) != nil || os.WriteFile(filepath.Join(dir, "glances.conf"), nil, 0o600) != nil {
		s.close()
		return session{}, runtimeError()
	}
	return s, nil
}

func (s session) close() { _ = os.RemoveAll(s.dir) }

// environ keeps the log in the private folder, and removes each variable that
// can add a setting. A setting can run commands or reach the network.
func (s session) environ() map[string]string {
	set := map[string]string{"XDG_CACHE_HOME": filepath.Join(s.dir, "cache"), "LOG_CFG": "", "DOCKER_HOST": ""}
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "GLANCES_") {
			set[name] = ""
		}
	}
	return set
}

func (s session) run(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	args = append([]string{"--config", filepath.Join(s.dir, "glances.conf")}, args...)
	ended, problem := wrap.Exec(ctx, s.call, s.program(args, s.environ(), timeout))
	if problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return nil, mapStderr(ended.Stderr)
	}
	return ended.Stdout, nil
}

// collect runs glances with only the named plugins, for a number of refreshes.
func (s session) collect(ctx context.Context, names []string, interval, refreshes int, args ...string) ([]byte, error) {
	args = append(args, "--disable-plugin", "all", "--enable-plugin", strings.Join(names, ","),
		"--time", strconv.Itoa(interval), "--stop-after", strconv.Itoa(refreshes))
	if slices.Contains(names, "processlist") || slices.Contains(names, "programlist") {
		args = append(args, "--export-process-filter", ".*")
	}
	return s.run(ctx, time.Duration(interval*refreshes)*time.Second+startup, args...)
}

// Read returns the statistics of the plugins after one interval, with rates.
func (c Client) Read(ctx context.Context, call provider.Call, names []string, interval int) (Snapshot, error) {
	names, err := choose(names, func(p Plugin) bool { return p.Read })
	if err != nil {
		return Snapshot{}, err
	}
	s, err := c.open(call)
	if err != nil {
		return Snapshot{}, err
	}
	defer s.close()
	// The first refresh has no rate and no process.
	out, err := s.collect(ctx, names, interval, 2, "--stdout-json", strings.Join(names, ","))
	if err != nil {
		return Snapshot{}, err
	}
	return decodeSnapshot(out, names)
}

// Sample returns one row of values per interval.
func (c Client) Sample(ctx context.Context, call provider.Call, stats []string, interval, samples int) (Table, error) {
	picks, err := parseStats(stats)
	if err != nil {
		return Table{}, err
	}
	s, err := c.open(call)
	if err != nil {
		return Table{}, err
	}
	defer s.close()
	var names, words []string
	for _, pick := range picks {
		words = append(words, pick.text)
		if !slices.Contains(names, pick.plugin) {
			names = append(names, pick.plugin)
		}
	}
	// The first refresh gives the header only.
	out, err := s.collect(ctx, names, interval, samples+1, "--stdout-csv", strings.Join(words, ","))
	if err != nil {
		return Table{}, err
	}
	return decodeTable(out, picks, samples)
}

// Modules returns the plugins and exporters of the installed glances.
func (c Client) Modules(ctx context.Context, call provider.Call) (found, exporters []string, err error) {
	s, err := c.open(call)
	if err != nil {
		return nil, nil, err
	}
	defer s.close()
	out, err := s.run(ctx, startup, "--modules-list")
	if err != nil {
		return nil, nil, err
	}
	return decodeModules(out)
}

// Summary returns the summary of glances, or the rendered template at path.
func (c Client) Summary(ctx context.Context, call provider.Call, path string, custom bool) (string, error) {
	if err := c.check(ctx, call); err != nil {
		return "", err
	}
	args := []string{"--fetch"}
	if custom {
		if err := checkTemplate(path); err != nil {
			return "", err
		}
		args = append(args, "--fetch-template", platform.FileArg(path))
	}
	s, err := c.open(call)
	if err != nil {
		return "", err
	}
	defer s.close()
	out, err := s.run(ctx, startup, args...)
	if err != nil {
		return "", err
	}
	text := string(out)
	if !utf8.ValidString(text) || !custom && !isSummary(text) {
		return "", runtimeError()
	}
	return text, nil
}

func checkTemplate(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return inputError(err, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return inputError(err, path)
	}
	defer func() { _ = f.Close() }()
	text, err := io.ReadAll(io.LimitReader(f, templateLimit+1))
	switch {
	case err != nil:
		return inputError(err, path)
	case len(text) > templateLimit:
		return Usage("large_template", path)
	case !utf8.Valid(text):
		return Usage("binary_template", path)
	}
	return nil
}
