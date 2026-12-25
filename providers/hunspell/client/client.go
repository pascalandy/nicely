// Package client runs hunspell behind typed requests, results, and errors.
package client

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// DefaultDictionary is what hunspell uses when no locale is set.
	DefaultDictionary = "en_US"

	sizeLimit = 64_000_000
)

// Client runs hunspell through sdk/wrap.
type Client struct{ Manifest []byte }

// Options selects the dictionaries and how hunspell reads the text.
type Options struct {
	Dictionary, Personal, Format    string
	Rare, CheckURL, CheckApostrophe bool
	FirstField                      bool
}

func (o Options) dictionary() string {
	if o.Dictionary == "" {
		return DefaultDictionary
	}
	return o.Dictionary
}

func (o Options) flags() []string {
	var args []string
	for _, f := range []struct {
		set  bool
		flag string
	}{{o.Rare, "-r"}, {o.CheckURL, "--check-url"}, {o.CheckApostrophe, "--check-apostrophe"}, {o.FirstField, "-1"}} {
		if f.set {
			args = append(args, f.flag)
		}
	}
	return args
}

// environment gives hunspell a UTF-8 locale with English messages.
// It also clears the variables that would add a dictionary that the caller did not name.
func environment() map[string]string {
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	return map[string]string{"LC_ALL": locale, "LANGUAGE": "", "DICTIONARY": "", "WORDLIST": ""}
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{Name: "hunspell", Args: args, Env: environment(), OutputLimit: sizeLimit, Manifest: c.Manifest, Input: input}
}

func (c Client) exec(ctx context.Context, call provider.Call, input string, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// prerequisite finds hunspell and checks its version.
func (c Client) prerequisite(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// session holds the private copy of one text and the arguments that every run on it shares.
type session struct {
	client     Client
	call       provider.Call
	input      string
	dictionary string
	dir        string
	file       string
	text       []byte
	args       []string
	// Lost reports that the dictionary encoding lacks a character of the text.
	Lost bool
}

func (s *session) close() { _ = os.RemoveAll(s.dir) }

// open checks a request and copies its files into a private folder.
// The copy has a fixed name, because hunspell picks a parser from the file name.
func (c Client) open(ctx context.Context, call provider.Call, input string, o Options) (*session, error) {
	text, format, err := readText(input, o.Format)
	if err != nil {
		return nil, err
	}
	return c.stage(ctx, call, input, text, format, o)
}

func (c Client) stage(ctx context.Context, call provider.Call, input string, text []byte, f format, o Options) (*session, error) {
	personal, err := readPersonal(o.Personal)
	if err != nil {
		return nil, err
	}
	if _, err := c.resolve(ctx, call, o.dictionary()); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "ncly-hunspell-")
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	s := &session{client: c, call: call, input: input, dictionary: o.dictionary(), dir: dir, text: text}
	s.file = filepath.Join(dir, "text"+f.suffix)
	s.args = []string{"-d", o.dictionary(), "-i", "UTF-8", "--no-default-personal"}
	if personal != nil {
		list := filepath.Join(dir, "personal")
		if err := os.WriteFile(list, personal, 0o600); err != nil {
			s.close()
			return nil, &RuntimeError{Err: err}
		}
		s.args = append(s.args, "-p", list)
	}
	s.args = append(append(s.args, o.flags()...), f.flags...)
	if err := os.WriteFile(s.file, text, 0o600); err != nil {
		s.close()
		return nil, &RuntimeError{Err: err}
	}
	return s, nil
}

// run starts hunspell on one staged file and refuses the failures that it hides behind exit 0.
func (s *session) run(ctx context.Context, file string, mode ...string) (wrap.Ended, error) {
	args := append(append(append([]string{}, s.args...), mode...), "--", file)
	ended, err := s.client.exec(ctx, s.call, s.input, args)
	if err != nil {
		return ended, err
	}
	s.Lost = s.Lost || strings.Contains(string(ended.Stderr), lostCharacters)
	return ended, mapStderr(s.dictionary, ended.Exit, ended.Stderr)
}

// lines runs one mode and returns its stdout as lines.
func (s *session) lines(ctx context.Context, mode ...string) ([]string, error) {
	ended, err := s.run(ctx, s.file, mode...)
	if err != nil {
		return nil, err
	}
	return splitLines(string(ended.Stdout)), nil
}

func splitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}
