// Package client runs eSpeak NG and checks each result before publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInput         = errors.New("invalid speech input")
	errOutput        = errors.New("invalid speech output")
	workingDirectory sync.Mutex
)

type Request struct {
	Verb, Text, Voice, Output string
	Dry, Force                bool
}
type Result struct {
	Text    string
	Size    int64
	Exists  bool
	Problem *contract.Outcome
}
type execute func(...string) ([]byte, error)

var sources = map[string][]string{"dictionary": {"en_list", "en_rules"}, "debug": {"en_list", "en_rules"}, "intonations": {"intonation"}, "tables": {"phonemes"}}

// Run shares input and destination checks across both modes.
func Run(ctx context.Context, c provider.Call, manifest []byte, r Request) (res Result, err error) {
	// The SDK runs one call per provider process. Serialize embedded callers too.
	workingDirectory.Lock()
	defer workingDirectory.Unlock()
	p := wrap.Program{Name: "espeak-ng", Manifest: manifest, Timeout: 60 * time.Second, Env: map[string]string{"LC_ALL": "C"}}
	if _, res.Problem = wrap.Check(ctx, c, p); res.Problem != nil {
		return res, errOutput
	}
	run := func(args ...string) ([]byte, error) {
		p.Args = args
		ended, problem := wrap.Exec(ctx, c, p)
		if problem != nil {
			res.Problem = problem
			return nil, errOutput
		}
		if badDiagnostic(ended.Stderr) {
			return nil, ErrInput
		}
		if ended.Exit != 0 {
			return nil, errOutput
		}
		return ended.Stdout, nil
	}
	if err = validate(r); err != nil {
		return res, err
	}
	if r.Voice != "" {
		if err = checkVoice(r.Voice, run); err != nil {
			return res, err
		}
	}
	if r.Output == "" {
		raw, e := run(speechArgs(r, "")...)
		if e != nil {
			return res, e
		}
		if !validText(raw, r.Verb) {
			return res, errOutput
		}
		res.Text = string(raw)
		res.Size = int64(len(raw))
		return res, nil
	}
	out := platform.FileOutput{Path: r.Output}
	err = out.Check()
	res.Exists = errors.Is(err, fs.ErrExist)
	if sources[r.Verb] != nil && (r.Dry || res.Exists && !r.Force) {
		if _, e := produce(r, run); e != nil {
			return res, e
		}
	}
	if res.Exists {
		if !r.Force {
			return res, fs.ErrExist
		}
		out.Replace = r.Force
	} else if err != nil {
		return res, ErrInput
	}
	if r.Dry {
		return res, nil
	}
	var content []byte
	res.Size, err = out.Publish(func(stage string) error {
		data, e := produce(r, run)
		if e != nil {
			return e
		}
		content = data
		return os.WriteFile(stage, content, 0o600)
	}, func(reader io.Reader) error {
		b, e := io.ReadAll(reader)
		if e != nil || !bytes.Equal(b, content) {
			return errOutput
		}
		return nil
	})
	return res, err
}

func validate(r Request) error {
	if r.Verb != "voices" && sources[r.Verb] == nil && (strings.IndexFunc(r.Text, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsNumber(c) }) < 0 || strings.ContainsRune(r.Text, 0) || !utf8.ValidString(r.Text) || len(r.Text) > 16384) {
		return ErrInput
	}
	switch r.Verb {
	case "voices", "phonemes", "trace", "ipa":
		return nil
	}
	if r.Output == "" || r.Output == "-" {
		return ErrInput
	}
	protected := sources[r.Verb]
	if r.Verb == "dictionary" || r.Verb == "debug" {
		protected = []string{"en_list", "en_rules", "en_extra", "en_listx"}
	}
	for _, name := range protected {
		if platform.CheckDistinctPaths(name, r.Output) != nil {
			return ErrInput
		}
	}
	return nil
}

func speechArgs(r Request, path string) []string {
	var a []string
	switch r.Verb {
	case "voices":
		return []string{"--voices"}
	case "render":
		a = []string{"-w", path}
	case "split":
		a = []string{"-w", path, "--split=1"}
	case "save":
		a = []string{"-q", "-x", "--phonout=" + path}
	default:
		a = []string{"-q", map[string]string{"trace": "-X", "ipa": "--ipa", "phonemes": "-x"}[r.Verb]}
	}
	if r.Voice != "" {
		a = append(a, "-v", r.Voice)
	}
	return append(a, "--", r.Text)
}

func validText(b []byte, verb string) bool {
	if len(bytes.TrimSpace(b)) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || b[len(b)-1] != '\n' {
		return false
	}
	if verb == "voices" {
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(lines) < 2 || !strings.HasPrefix(lines[0], "Pty Language") {
			return false
		}
		for _, line := range lines[1:] {
			if len(strings.Fields(line)) < 5 {
				return false
			}
		}
	}
	return true
}
