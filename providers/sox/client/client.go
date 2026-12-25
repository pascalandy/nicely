// Package client runs sox through sdk/wrap on private names, and decodes each result before its publication.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "sox"

// Client holds the manifest that declares sox.
type Client struct{ Manifest []byte }

// session is one private folder. sox only ever sees names that the session chose.
// So no path of the caller reads as an address, a command, a pattern, a device, or an effect.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	// before holds the parts of a split that stood there before the work.
	before map[string]fs.FileInfo
	count  int
	// names gives the path of the caller behind each private name, for the messages of sox.
	names []string
}

// plainDir names a folder that sox reads literally.
var plainDir = regexp.MustCompile(`^/[A-Za-z0-9/._+-]*$`)

// open checks sox, then makes the private folder. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest}
	if _, problem := wrap.Check(ctx, call, s.program(nil)); problem != nil {
		return nil, nil, &WrapError{*problem}
	}
	parent := os.TempDir()
	if !plainDir.MatchString(parent) {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "ncly-sox-")
	if err != nil {
		return nil, nil, err
	}
	s.dir = dir
	return s, func() { _ = os.RemoveAll(dir) }, nil
}

// program clears each variable that changes the options or the device of sox. A plugin comes only from the private folder.
func (s *session) program(args []string) wrap.Program {
	env := map[string]string{"SOX_OPTS": "", "AUDIODRIVER": "", "AUDIODEV": "", "OSS_AUDIODEV": "", "MIXERDEV": "", "LADSPA_PATH": s.dir}
	return wrap.Program{Name: program, Args: args, Manifest: s.manifest, Env: env}
}

// path gives an unused name in the private folder.
func (s *session) path(suffix string) string {
	s.count++
	return filepath.Join(s.dir, "f"+strconv.Itoa(s.count)+suffix)
}

// link gives a private name to a file of the caller. It keeps the path as the caller wrote it, because a cleaned path can name another file.
func (s *session) link(path, suffix string) (string, error) {
	target := path
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		target = wd + "/" + path
	}
	name := s.path(suffix)
	if err := os.Symlink(target, name); err != nil {
		return "", err
	}
	s.names = append(s.names, name, path)
	return name, nil
}

func (s *session) exec(p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(s.ctx, s.call, p)
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// sox runs one processing chain and sorts what it printed. The random numbers start from the same seed, so a repeated call gives the same file.
func (s *session) sox(args ...string) (report, error) {
	ended, err := s.exec(s.program(append([]string{"-R", "--temp", s.dir}, args...)))
	if err != nil {
		return report{}, err
	}
	return s.report(ended), nil
}

// show turns the private names of a text into the paths of the caller.
func (s *session) show(text string) string {
	text = strings.NewReplacer(s.names...).Replace(text)
	return strings.ReplaceAll(text, s.dir+"/", "")
}

// drift reports an answer of sox that the client cannot read.
func drift(what string) error { return errors.New("sox gave an unknown answer: " + what) }
