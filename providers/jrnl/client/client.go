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
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const sizeLimit = 64_000_000

// Client runs jrnl through sdk/wrap.
type Client struct{ Manifest []byte }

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

func (c Client) program(input string, env map[string]string, args []string) wrap.Program {
	return wrap.Program{Name: "jrnl", Args: args, Env: env, OutputLimit: sizeLimit, Manifest: c.Manifest, Input: input}
}

// prerequisite finds jrnl and checks its version.
func (c Client) prerequisite(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil, nil)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// session is the private folder of one call.
type session struct {
	client Client
	call   provider.Call
	dir    string
	input  string
}

func (c Client) session(ctx context.Context, call provider.Call, input string) (*session, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "ncly-jrnl-")
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	return &session{client: c, call: call, dir: dir, input: input}, nil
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

// run starts jrnl with a private config. Every exit other than 0 is a failure.
func (s *session) run(ctx context.Context, config string, args ...string) (wrap.Ended, error) {
	env := map[string]string{
		"HOME": s.dir, "XDG_CONFIG_HOME": s.dir + "/config", "XDG_DATA_HOME": s.dir + "/data",
		"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONHASHSEED": "0", "PYTHONPATH": "",
		"COLUMNS": "200", "NO_COLOR": "1", "FORCE_COLOR": "",
	}
	ended, problem := wrap.Exec(ctx, s.call, s.client.program(s.input, env, append([]string{"--config-file", config}, args...)))
	if problem != nil {
		return ended, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return ended, &RuntimeError{Err: fmt.Errorf("exit %d", ended.Exit)}
	}
	return ended, nil
}

// book is a private copy of one journal.
type book struct {
	*session
	file, config string
	set          settings
	entries      []Entry
}

var firstDate = regexp.MustCompile(`^\[[^\]]+\] ([^\n]*)`)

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
	first := firstDate.FindSubmatch(text)
	if !blank && first == nil {
		return nil, invalid
	}
	b := &book{session: s, set: set, file: filepath.Join(s.dir, name+".txt")}
	if err := os.WriteFile(b.file, text, 0o600); err != nil {
		return nil, &RuntimeError{Err: err}
	}
	var err error
	if b.config, err = s.config(name, set, map[string]any{"default": b.file}); err != nil {
		return nil, err
	}
	if b.entries, err = b.read(ctx); err != nil {
		return nil, err
	}
	// jrnl drops the text before the first date that it can read, so that date must be the first one.
	if !blank && !slices.ContainsFunc(b.entries, func(e Entry) bool {
		return strings.HasPrefix(strings.Trim(string(first[1]), " \t\r*"), strings.Trim(e.Title, " \t\r*"))
	}) {
		return nil, invalid
	}
	return b, nil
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
	return decodeEntries(ended.Stdout)
}

// none reports a search without a result, which jrnl tells only on stderr.
func none(ended wrap.Ended) bool {
	return strings.TrimSpace(string(ended.Stdout)) == "" && strings.Contains(string(ended.Stderr), "no entries found")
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
	var answer struct{ Entries *[]rawEntry }
	if json.Unmarshal(raw, &answer) != nil || answer.Entries == nil {
		return nil, errShape
	}
	found := make([]Entry, 0, len(*answer.Entries))
	for _, r := range *answer.Entries {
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
