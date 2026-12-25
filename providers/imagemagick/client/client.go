// Package client runs magick through sdk/wrap on private copies, and decodes each result before its publication.
package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "magick"

// Client holds the manifest that declares magick.
type Client struct{ Manifest []byte }

// session is one private folder. magick only ever sees names that the session chose.
// So no path of the caller reads as a format, a frame, a pattern, or an option.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	count    int
}

// plainDir names a folder that magick reads literally.
var plainDir = regexp.MustCompile(`^/[A-Za-z0-9/._+-]*$`)

// open checks magick, then makes the private folder. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest}
	if _, problem := wrap.Check(ctx, call, s.program(nil)); problem != nil {
		return nil, nil, &WrapError{*problem}
	}
	parent := os.TempDir()
	if !plainDir.MatchString(parent) {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "ncly-imagemagick-")
	if err != nil {
		return nil, nil, err
	}
	s.dir = dir
	return s, func() { _ = os.RemoveAll(dir) }, nil
}

// program clears the variables and the user configuration that change the results of magick.
// It keeps the resource limits: magick reads an empty limit as zero, and a limit only makes a call fail.
func (s *session) program(args []string) wrap.Program {
	env := map[string]string{"LC_ALL": "C"}
	for _, name := range []string{"CODER_FILTER_PATH", "CONFIGURE_PATH", "DEBUG", "FILTER_MODULE_PATH", "FONT_PATH", "HOME", "OCL_DEVICE", "PRECISION"} {
		env["MAGICK_"+name] = ""
	}
	if s.dir != "" {
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "MAGICK_TEMPORARY_PATH", "MAGICK_TMPDIR"} {
			env[name] = s.dir
		}
	}
	return wrap.Program{Name: program, Args: args, Manifest: s.manifest, Env: env}
}

// path gives an unused name in the private folder.
func (s *session) path(suffix string) string {
	s.count++
	return filepath.Join(s.dir, "f"+strconv.Itoa(s.count)+suffix)
}

func (s *session) run(args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(s.ctx, s.call, s.program(args))
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// magick runs one command that prints nothing on stderr when it works.
// magick can exit 0 after a failure that only its stderr shows, so any text there is a failure.
func (s *session) magick(args ...string) (string, error) {
	ended, err := s.run(args...)
	if err != nil {
		return "", err
	}
	if ended.Exit != 0 || complaints(ended.Stderr) != "" {
		return "", mapStderr(string(ended.Stderr))
	}
	return string(ended.Stdout), nil
}

// conjure runs an MSL script. It exits 1 after a success too, so only its stderr and the decoded files tell.
func (s *session) conjure(path string) error {
	ended, err := s.run("conjure", "MSL:"+path)
	if err != nil {
		return err
	}
	if ended.Exit > 1 || complaints(ended.Stderr) != "" {
		return mapStderr(string(ended.Stderr))
	}
	return nil
}

// drift reports an answer of magick that the client cannot read.
func drift(what string) error { return errors.New("magick gave an unknown answer: " + what) }
