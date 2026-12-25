// Package client runs gm through sdk/wrap on private copies, and decodes each result before its publication.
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

const program = "gm"

// Client holds the manifest that declares gm.
type Client struct{ Manifest []byte }

// session is one private folder. gm only ever sees names that the session chose.
// So no path of the caller reads as a format, a frame, a pattern, or an option.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	font     string
	count    int
}

// plainDir names a folder that gm reads literally.
var plainDir = regexp.MustCompile(`^/[A-Za-z0-9/._+-]*$`)

// open checks gm, then makes the private folder. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest}
	if _, problem := wrap.Check(ctx, call, s.program(nil)); problem != nil {
		return nil, nil, &WrapError{*problem}
	}
	parent := os.TempDir()
	if !plainDir.MatchString(parent) {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "ncly-graphicsmagick-")
	if err != nil {
		return nil, nil, err
	}
	s.dir = dir
	return s, func() { _ = os.RemoveAll(dir) }, nil
}

// program clears each variable that changes the limits, the modules, or the log of gm.
func (s *session) program(args []string) wrap.Program {
	env := map[string]string{"LC_ALL": "C"}
	for _, name := range []string{
		"ACCESS_MONITOR", "CODER_MODULE_PATH", "CODER_STABILITY", "CONFIGURE_PATH", "DEBUG", "DEBUG_EXIF", "FILTER_MODULE_PATH",
		"IOBUF_SIZE", "IO_FSYNC", "LIMIT_DISK", "LIMIT_FILES", "LIMIT_HEIGHT", "LIMIT_IMAGES", "LIMIT_MAP", "LIMIT_MEMORY",
		"LIMIT_PIXELS", "LIMIT_READ", "LIMIT_WIDTH", "LIMIT_WRITE", "MMAP_READ", "ROTATE_TILE_GEOMETRY", "SKIP_RENDERING",
	} {
		env["MAGICK_"+name] = ""
	}
	if s.dir != "" {
		env["HOME"], env["MAGICK_TMPDIR"] = s.dir, s.dir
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

// gm runs one command that prints nothing on stderr when it works.
// gm can exit 0 after a failure that only its stderr shows, so any text there is a failure.
func (s *session) gm(args ...string) (string, error) {
	ended, err := s.run(args...)
	if err != nil {
		return "", err
	}
	if ended.Exit != 0 || complaints(ended.Stderr) != "" {
		return "", mapStderr(string(ended.Stderr))
	}
	return string(ended.Stdout), nil
}

// drift reports an answer of gm that the client cannot read.
func drift(what string) error { return errors.New("gm gave an unknown answer: " + what) }
