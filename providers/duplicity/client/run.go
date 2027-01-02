package client

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type (
	Client struct {
		Manifest []byte
		renameFn func(string, string) error
	}
	Result struct {
		CleanupFailed        bool
		Leftover             string
		Count, SourceEntries int
		Report               string
	}
)

// Stopped reports the signal that interrupted confirmation or publication.
func Stopped(ctx context.Context) contract.Outcome {
	return contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}
}

func (c Client) program() wrap.Program {
	return wrap.Program{
		Name:     "duplicity",
		Manifest: c.Manifest,
		Env: map[string]string{
			"LC_ALL":           "C",
			"TZ":               "UTC0",
			"PASSPHRASE":       "",
			"SIGN_PASSPHRASE":  "",
			"BACKEND_PASSWORD": "",
			"FTP_PASSWORD":     "",
			"PYDEVD":           "",
		},
		OutputLimit: 16 << 20,
	}
}

func (c Client) Check(ctx context.Context, call provider.Call) *contract.Outcome {
	// Duplicity probes GnuPG before it parses --no-encryption.
	if _, bad := wrap.Check(ctx, call, wrap.Program{Name: "gpg", Manifest: c.Manifest}); bad != nil {
		return bad
	}
	_, failure := wrap.Check(ctx, call, c.program())
	return failure
}

func (p Plan) arguments(cache, stage string) []string {
	args := []string{p.Operation, "--no-encryption", "--archive-dir", cache}
	repo := "file://" + p.Repository
	switch {
	case p.Retention:
		args = append(args, "--force")
		if p.Value != "" {
			args = append(args, p.Value)
		}
		return append(args, "file://"+stage)
	case p.Operation == "restore":
		if p.Time != "" {
			args = append(args, "--restore-time", p.Time)
		}
		if p.Path != "" {
			args = append(args, "--path-to-restore="+p.Path)
			stage = filepath.Join(stage, filepath.Base(p.Path))
		}
		return append(args, repo, stage)
	case p.Operation == "verify":
		return append(args, repo, p.Source)
	case p.Source != "":
		if p.Pattern != "" {
			args = append(args, "--exclude="+p.Pattern)
		}
		return append(args, "--current-time", p.Value, "--allow-source-mismatch", p.Source, "file://"+stage)
	default:
		return append(args, repo)
	}
}

// A retention command may unlink only files in the private copy.
func (c Client) Run(ctx context.Context, call provider.Call, p Plan) (result Result, bad *contract.Outcome, err error) {
	parent := ""
	if p.Output != "" {
		if err := p.checkDestination(ctx); err != nil {
			return result, nil, err
		}
		parent = filepath.Dir(p.Output)
	}
	w, err := newWorkspace(parent, p.Output)
	if err != nil {
		return result, nil, err
	}
	defer func() { w.finish(&result, err, p.before["."].info) }()
	work := w.path
	xdgCache := filepath.Join(work, "xdg-cache")
	xdgConfig := filepath.Join(work, "xdg-config")
	gnupg := filepath.Join(work, "gnupg")
	for _, dir := range []string{xdgCache, xdgConfig, gnupg} {
		if err = os.Mkdir(dir, 0o700); err != nil {
			return result, nil, err
		}
	}
	stage := filepath.Join(work, "result")
	var staged *os.Root
	if p.Output != "" {
		if err := w.work.Mkdir("result", 0o700); err != nil {
			return result, nil, err
		}
		staged, err = w.work.OpenRoot("result")
		if err != nil {
			return result, nil, err
		}
		defer func() { _ = staged.Close() }()
		if p.Operation != "restore" {
			if err := p.copyRepository(stage); err != nil {
				return result, nil, err
			}
		}
	}
	program := c.program()
	program.Env["HOME"] = work
	program.Env["TMPDIR"] = work
	program.Env["TEMP"] = work
	program.Env["TMP"] = work
	program.Env["XDG_CACHE_HOME"] = xdgCache
	program.Env["XDG_CONFIG_HOME"] = xdgConfig
	program.Env["GNUPGHOME"] = gnupg
	cache := filepath.Join(work, "cache")
	listing := filepath.Join(work, "listing.log")
	if !w.attached() {
		return result, nil, ErrOccupied
	}
	var ended wrap.Ended
	if p.Operation == "restore" {
		ended, bad, err = p.restore(ctx, call, program, cache, stage)
	} else {
		program.Args = p.arguments(cache, stage)
		if p.Operation == "list-current-files" {
			program.Args = append(program.Args, "--log-file", listing)
		}
		ended, bad = wrap.Exec(ctx, call, program)
	}
	if bad != nil || err != nil {
		return result, bad, err
	}
	if ended.Exit != 0 || len(ended.Stderr) != 0 {
		return result, nil, mapStderr(ended.Stderr)
	}
	if !w.attached() {
		return result, nil, ErrOccupied
	}
	text := strings.TrimSpace(string(ended.Stdout))
	const end = "Duplicity backup complete."
	if !strings.HasSuffix(text, end) {
		return result, nil, errFailed
	}
	if p.Output == "" {
		result, err = report(p.Operation, strings.TrimSuffix(text, end))
		if err == nil && p.Operation == "list-current-files" && !listingCountMatches(listing, result.Count) {
			return Result{}, nil, errFailed
		}
		if err == nil && p.Operation == "verify" {
			bad, err = checkContents(ctx, call, program, work, p.Repository, p.Source)
			return result, bad, err
		}
		return result, nil, err
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return result, nil, err
	}
	result.Count = len(entries)
	if p.Source != "" {
		match := sourceCount.FindStringSubmatch(text)
		if len(match) != 2 || !strings.Contains(text, "\nErrors 0\n") || result.Count == 0 {
			return result, nil, errFailed
		}
		result.SourceEntries, err = strconv.Atoi(match[1])
		if err != nil {
			return result, nil, errFailed
		}
	}
	if p.Source != "" && p.Pattern == "" {
		bad, err := checkContents(ctx, call, program, work, stage, p.Source)
		if bad != nil || err != nil {
			return result, bad, err
		}
	}
	if p.Operation == "restore" && p.Path != "" && result.Count != 1 {
		return result, nil, errFailed
	}
	if err = privateTree(ctx, staged); err != nil {
		return result, nil, err
	}
	opened, err := staged.Stat(".")
	if err != nil {
		return result, nil, err
	}
	current, err := w.work.Lstat("result")
	if err != nil || !os.SameFile(opened, current) {
		return result, nil, ErrOccupied
	}
	return result, nil, c.publish(ctx, w, p, treeUnchanged)
}

var (
	sourceCount = regexp.MustCompile(`(?m)^SourceFiles ([0-9]+)$`)
	sets        = regexp.MustCompile(`(?m)^Number of contained backup sets: ([0-9]+)$`)
	compared    = regexp.MustCompile(`(?m)^Verify complete: ([0-9]+) file\(s\) compared, 0 difference\(s\) found\.$`)
	entry       = regexp.MustCompile(`^[A-Z][a-z]{2} [A-Z][a-z]{2} [ 0-9][0-9] [0-9]{2}:[0-9]{2}:[0-9]{2} [0-9]{4} (.+)$`)
)

func listPreamble(line string) bool {
	return line == "" ||
		line == "Local and Remote metadata are synchronized, no sync needed." ||
		line == "Synchronizing remote metadata to local cache..." ||
		(strings.HasPrefix(line, "Copying ") && strings.HasSuffix(line, " to local cache.")) ||
		(strings.HasPrefix(line, "Deleting local ") && strings.HasSuffix(line, " (not authoritative at backend).")) ||
		strings.HasPrefix(line, "Last full backup date: ")
}

// A filename can contain a newline followed by a valid timestamp. Duplicity
// writes one INFO 10 record per path to its machine log, escaping newlines.
func listingCountMatches(path string, want int) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	scan := bufio.NewScanner(f)
	count := 0
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "INFO 10 ") {
			count++
		}
	}
	return scan.Err() == nil && count == want
}

func parseListing(text string) (Result, error) {
	var r Result
	body := strings.TrimSuffix(text, "\n")
	if body == "" || strings.ContainsRune(body, '\r') {
		return r, errFailed
	}
	var paths []string
	seen := map[string]struct{}{}
	inEntries := false
	for _, line := range strings.Split(body, "\n") {
		if m := entry.FindStringSubmatch(line); len(m) == 2 {
			inEntries = true
			path := m[1]
			if _, dup := seen[path]; dup {
				return r, errFailed
			}
			seen[path] = struct{}{}
			paths = append(paths, path)
			continue
		}
		if inEntries || !listPreamble(line) {
			return r, errFailed
		}
	}
	if len(paths) == 0 {
		return r, errFailed
	}
	return Result{Count: len(paths), Report: strings.Join(paths, "\n")}, nil
}

func report(op, text string) (Result, error) {
	var r Result
	if op == "list-current-files" {
		return parseListing(text)
	}
	pattern := sets
	if op == "verify" {
		pattern = compared
	}
	matches := pattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return r, errFailed
	}
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return r, errFailed
		}
		r.Count += n
	}
	r.Report = strings.TrimSpace(text)
	return r, nil
}

// Check the bytes before publishing a backup. An incremental run can
// otherwise miss a change within the previous modification second.
func checkContents(ctx context.Context, call provider.Call, program wrap.Program, work, repo, source string) (*contract.Outcome, error) {
	restore := Plan{Operation: "restore", Repository: repo}
	target := filepath.Join(work, "recovered")
	program.Args = restore.arguments(filepath.Join(work, "cache"), target)
	recovered, bad := wrap.Exec(ctx, call, program)
	if bad != nil {
		return bad, nil
	}
	if recovered.Exit != 0 || len(recovered.Stderr) != 0 || !strings.HasSuffix(strings.TrimSpace(string(recovered.Stdout)), "Duplicity backup complete.") {
		return nil, mapStderr(recovered.Stderr)
	}
	return nil, compare(ctx, target, source)
}
