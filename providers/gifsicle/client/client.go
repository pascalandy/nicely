// Package client runs gifsicle through sdk/wrap on private copies, and decodes each result before publication.
package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares gifsicle.
type Client struct{ Manifest []byte }

// Request describes one call. Flags and Lists hold the flags that the caller set.
type Request struct {
	Verb          string
	Inputs        []string
	Output        string
	Flags         map[string]string
	Lists         map[string][]string
	DryRun, Force bool
	// Confirm asks for one replacement in a terminal. It is nil without a terminal.
	Confirm func(path string) error
}

func (r Request) on(name string) bool { return r.Flags[name] == "true" }

// session holds the private copies of the inputs of one call.
type session struct {
	client Client
	call   provider.Call
	dir    string
	names  []string // The paths of the caller, in the order of list.
	copies []string
	list   []*picture
	bytes  []int64
}

func (c Client) open(call provider.Call) (*session, error) {
	dir, err := os.MkdirTemp("", "ncly-gifsicle-")
	if err != nil {
		return nil, err
	}
	return &session{client: c, call: call, dir: dir}, nil
}

func (s *session) close() { _ = os.RemoveAll(s.dir) }

// read checks one file of the caller and copies it, so gifsicle sees the checked bytes under a plain name.
func (s *session) read(path, name string) ([]byte, string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, "", invalid("input", "%s", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", invalid("input", "%s", err)
	}
	if info.Size() > maxBytes {
		return nil, "", &LargeError{path}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", invalid("input", "%s", err)
	}
	copied := filepath.Join(s.dir, name)
	return raw, copied, os.WriteFile(copied, raw, 0o600)
}

// add reads one GIF, without its pixels.
func (s *session) add(path string) error {
	raw, copied, err := s.read(path, "in-"+strconv.Itoa(len(s.list))+".gif")
	if err != nil {
		return err
	}
	p, err := parse(raw)
	if err != nil {
		return &ImageError{path}
	}
	if !p.fits() {
		return &LargeError{path}
	}
	s.names, s.copies = append(s.names, path), append(s.copies, copied)
	s.list, s.bytes = append(s.list, p), append(s.bytes, int64(len(raw)))
	return nil
}

// decode refuses a GIF with a damaged frame. gifsicle repairs one with exit 0.
func (s *session) decode() error {
	for i, p := range s.list {
		for n := range p.frames {
			if _, err := p.frames[n].pixels(); err != nil {
				return &ImageError{s.names[i]}
			}
		}
	}
	return nil
}

func (s *session) load(paths []string) error {
	for _, path := range paths {
		if err := s.add(path); err != nil {
			return err
		}
	}
	return nil
}

// run starts gifsicle in English, and gives what it wrote on stdout and stderr.
func (s *session) run(ctx context.Context, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, s.call, wrap.Program{
		Name: "gifsicle", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: s.client.Manifest,
		Input: s.names[0], OutputLimit: 64_000_000,
	})
	if problem != nil {
		return ended, &WrapError{Outcome: *problem}
	}
	stderr, path := string(ended.Stderr), s.names[0]
	for i, name := range s.names {
		// gifsicle starts a message with the path of the copy that it is about.
		if strings.Contains(stderr, s.copies[i]+":") {
			path = name
			break
		}
	}
	return ended, mapEnd(path, ended.Exit, stderr)
}
