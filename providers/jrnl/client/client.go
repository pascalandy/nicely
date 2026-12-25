// Package client runs jrnl behind typed requests, results, and errors.
//
// jrnl creates a missing journal when it reads, writes its config again, and exits 0 for many failures.
// So it only gets private copies. The client checks each result before it touches a file of the user.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const sizeLimit = 64_000_000

// Client runs jrnl through sdk/runner, because one call runs it several times after a single check.
type Client struct {
	Manifest []byte

	path string
}

// Entry is one entry of a journal.
type Entry struct {
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	Date    string   `json:"date"`
	Time    string   `json:"time"`
	Tags    []string `json:"tags"`
	Starred bool     `json:"starred"`
}

// key holds every field, so two entries with one key are the same.
func (e Entry) key() string {
	text, _ := json.Marshal(e)
	return string(text)
}

// checked finds jrnl, checks its version once, and keeps its path for every run of the call.
func (c Client) checked(ctx context.Context, call provider.Call) (Client, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: "jrnl", Manifest: c.Manifest})
	if problem != nil {
		return c, &WrapOutcomeError{Outcome: *problem}
	}
	c.path = found.Path
	return c, nil
}

// session is the private folder of one call.
type session struct {
	client Client
	dir    string
	input  string
	// zone replaces the time zone of the user when it is not empty.
	zone string
}

// session makes the private folder. The caller checked the program before it read any file.
func (c Client) session(input string) (*session, error) {
	dir, err := os.MkdirTemp("", "ncly-jrnl-")
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	return &session{client: c, dir: dir, input: input}, nil
}

func (s *session) close() { _ = os.RemoveAll(s.dir) }

// config writes a private config, so jrnl never reads or writes the one of the user.
func (s *session) config(name string, set settings, journals map[string]any) (string, error) {
	path := filepath.Join(s.dir, name+".yaml")
	text, err := yamlText(map[string]any{
		"version": "4.6", "encrypt": false, "timeformat": set.timeFormat, "tagsymbols": set.tagSymbols,
		"default_hour": set.hour, "default_minute": set.minute, "journals": journals,
	})
	if err == nil {
		err = os.WriteFile(path, text, 0o600)
	}
	if err != nil {
		return "", &RuntimeError{Err: err}
	}
	return path, nil
}

// yamlText writes JSON values under plain keys. A config that starts with a brace would be one of jrnl 1.
func yamlText(top map[string]any) ([]byte, error) {
	var text []byte
	for key, value := range top {
		line, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		text = fmt.Appendf(text, "%s: %s\n", key, line)
	}
	return text, nil
}

// answer is what one run of jrnl printed.
type answer struct{ stdout, stderr string }

// run starts jrnl with a private config. Every exit other than 0 is a failure.
func (s *session) run(ctx context.Context, config string, args ...string) (answer, error) {
	env := map[string]string{
		"HOME": s.dir, "XDG_CONFIG_HOME": s.dir + "/config", "XDG_DATA_HOME": s.dir + "/data",
		"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONHASHSEED": "0", "PYTHONPATH": "",
		"COLUMNS": "200", "NO_COLOR": "1", "FORCE_COLOR": "",
	}
	if s.zone != "" {
		env["TZ"] = s.zone
	}
	stdout, stderr := runner.Capture{Limit: sizeLimit}, runner.Capture{Limit: sizeLimit}
	result, err := runner.Run(ctx, runner.Program{
		Path: s.client.path, Args: append([]string{"--config-file", config}, args...), Stdout: &stdout, Stderr: &stderr,
		Env: runner.Environ(os.Environ(), env),
	})
	switch {
	case ctx.Err() != nil:
		return answer{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
	case err != nil:
		return answer{}, &RuntimeError{Err: err}
	case stdout.Over():
		return answer{}, errShape
	case result.Exit != 0:
		return answer{}, &RuntimeError{Err: fmt.Errorf("exit %d", result.Exit)}
	}
	return answer{stdout: string(stdout.Bytes()), stderr: string(stderr.Bytes())}, nil
}

// book is a private copy of one journal.
type book struct {
	*session
	file, config string
	set          settings
	entries      []Entry
}

// probe is an entry that stands before the text of a journal in a second private copy.
// jrnl drops the text before the first date that it can read. Here that text lands in the body of the probe.
const (
	probeText  = "[1970-01-01 01:01] ncly\n"
	probeTitle = "ncly"
	probeDate  = "1970-01-01"
)

// splitProbe takes the probe out of the entries. It reports false when the probe holds a part of the journal.
func splitProbe(entries []Entry) ([]Entry, bool) {
	at := slices.IndexFunc(entries, func(e Entry) bool { return e.Date == probeDate && e.Title == probeTitle })
	if at < 0 || entries[at].Body != "" {
		return nil, false
	}
	return slices.Delete(entries, at, at+1), true
}

// open copies the text of a journal and reads all its entries.
func (s *session) open(ctx context.Context, name, subject string, set settings, text []byte) (*book, error) {
	invalid := &SubjectError{Code: CodeInvalidJournal, Subject: subject}
	if !utf8.Valid(text) || slices.Contains(text, 0) {
		return nil, invalid
	}
	blank := strings.TrimSpace(string(text)) == ""
	if blank {
		// jrnl makes an entry of a blank line.
		text = nil
	}
	if !blank && !strings.HasPrefix(strings.TrimSpace(string(text)), "[") {
		return nil, invalid
	}
	b := &book{session: s, set: set, file: filepath.Join(s.dir, name+".txt"), entries: []Entry{}}
	if err := os.WriteFile(b.file, text, 0o600); err != nil {
		return nil, &RuntimeError{Err: err}
	}
	var err error
	if b.config, err = s.config(name, set, map[string]any{"default": b.file}); err != nil {
		return nil, err
	}
	if blank {
		return b, nil
	}
	if err := b.readAll(ctx, name, text); err != nil {
		return nil, err
	}
	if b.entries == nil {
		return nil, invalid
	}
	fixed, err := b.fixed(ctx)
	if err != nil {
		return nil, err
	}
	if !fixed {
		return nil, invalid
	}
	return b, nil
}

// readAll reads every entry behind the probe. It leaves no entries when jrnl would drop a part of the text.
func (b *book) readAll(ctx context.Context, name string, text []byte) error {
	file := filepath.Join(b.dir, name+"-probe.txt")
	if err := os.WriteFile(file, append([]byte(probeText), text...), 0o600); err != nil {
		return &RuntimeError{Err: err}
	}
	config, err := b.session.config(name+"-probe", b.set, map[string]any{"default": file})
	if err != nil {
		return err
	}
	front := *b
	front.config = config
	found, err := front.read(ctx)
	if err != nil {
		return err
	}
	if rest, whole := splitProbe(found); whole {
		b.entries = rest
	} else {
		b.entries = nil
	}
	return nil
}

// fixed tells whether every date is written in the journal. jrnl gives today to an entry whose date it cannot read,
// and the next change of the journal would save that wrong date. See sources/jrnl-unread-dates.txt.
func (b *book) fixed(ctx context.Context) (bool, error) {
	now := time.Now()
	near := func(e Entry) bool {
		return e.Date >= now.AddDate(0, 0, -1).Format(time.DateOnly) && e.Date <= now.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	if !slices.ContainsFunc(b.entries, near) {
		return true, nil
	}
	// The two zones are 26 hours apart, so at least one of them has another date than the user. Only an unread date moves with it.
	b.zone = "UTC12"
	if now.UTC().Add(-12*time.Hour).Format(time.DateOnly) == now.Format(time.DateOnly) {
		b.zone = "UTC-14"
	}
	defer func() { b.zone = "" }()
	moved, err := b.read(ctx)
	lost, _ := compare(b.entries, moved)
	return len(lost) == 0, err
}

// read returns the entries that the filters of jrnl select.
func (b *book) read(ctx context.Context, filters ...string) ([]Entry, error) {
	ended, err := b.run(ctx, b.config, append(slices.Clone(filters), "--format", "json")...)
	if err != nil {
		return nil, err
	}
	if none(ended) {
		return []Entry{}, nil
	}
	return decodeEntries([]byte(ended.stdout))
}

// none reports a search without a result, which jrnl tells only on stderr.
func none(got answer) bool {
	return strings.TrimSpace(got.stdout) == "" && strings.Contains(got.stderr, "no entries found")
}

type rawEntry struct {
	Title, Body, Date, Time *string
	Tags                    *[]string
	Starred                 *bool
}

func (r rawEntry) entry() (Entry, bool) {
	if r.Title == nil || r.Body == nil || r.Date == nil || r.Time == nil || r.Tags == nil || r.Starred == nil {
		return Entry{}, false
	}
	tags := append([]string{}, *r.Tags...)
	slices.Sort(tags)
	return Entry{Title: *r.Title, Body: *r.Body, Date: *r.Date, Time: *r.Time, Tags: tags, Starred: *r.Starred}, true
}

func decodeEntries(raw []byte) ([]Entry, error) {
	var parsed struct{ Entries *[]rawEntry }
	if json.Unmarshal(raw, &parsed) != nil || parsed.Entries == nil {
		return nil, errShape
	}
	found := make([]Entry, 0, len(*parsed.Entries))
	for _, r := range *parsed.Entries {
		e, ok := r.entry()
		if !ok {
			return nil, errShape
		}
		found = append(found, e)
	}
	return found, nil
}

// compare returns the entries that only one of the two lists holds, and counts repeats.
func compare(before, after []Entry) (lost, added []Entry) {
	count := map[string]int{}
	for _, e := range before {
		count[e.key()]++
	}
	for _, e := range after {
		if count[e.key()] == 0 {
			added = append(added, e)
			continue
		}
		count[e.key()]--
	}
	for _, e := range before {
		if count[e.key()] > 0 {
			lost = append(lost, e)
			count[e.key()]--
		}
	}
	return lost, added
}
