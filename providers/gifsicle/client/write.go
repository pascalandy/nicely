package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// File is one result, published or planned.
type File struct {
	Path     string
	Bytes    int64
	Frame    int // The number of an exploded frame in its input.
	Replaces bool
	raw      []byte
}

// Result describes what a call wrote, or what a dry run made and dropped.
type Result struct {
	Facts
	InputBytes, Bytes int64
	Files             []File
	// SameFrames says whether the result shows the wanted frames, pixel by pixel. It is nil when the pixels must change.
	SameFrames *bool
	Messages   []string
}

// Write runs one command that makes GIFs. A dry run makes the same GIFs in a private folder,
// so it refuses what a run refuses.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	s, err := c.open(call)
	if err != nil {
		return Result{}, err
	}
	defer s.close()
	res, t := Result{Files: []File{{Path: r.Output}}}, task{}
	prepare := func() error {
		if err := s.load(append(append([]string{}, r.Inputs...), r.Lists["add"]...)); err != nil {
			return err
		}
		for _, n := range s.bytes {
			res.InputBytes += n
		}
		t, err = plans[r.Verb](s, r)
		return err
	}
	work := func() error {
		if err := prepare(); err != nil {
			return err
		}
		return s.make(ctx, t, r, &res)
	}
	if r.Verb == "explode" {
		// The input gives the number of outputs, so it is read before their paths are known.
		if err := prepare(); err != nil {
			return Result{}, err
		}
		res.Files = nil
		for _, n := range t.parts {
			res.Files = append(res.Files, File{Path: s.partPath(t, r.Output, n), Frame: n})
		}
		work = func() error { return s.make(ctx, t, r, &res) }
	}
	for i := range res.Files {
		if err := r.reserve(&res.Files[i]); err != nil {
			return Result{}, err
		}
	}
	if r.DryRun {
		err = work()
	} else {
		err = publish(res.Files, r.Force, work)
	}
	return res, err
}

// make decodes the inputs, runs gifsicle, and decodes and checks what it made.
func (s *session) make(ctx context.Context, t task, r Request, res *Result) error {
	if err := s.decode(); err != nil {
		return err
	}
	stage := filepath.Join(s.dir, "out")
	ended, err := s.run(ctx, append(t.args, "--output", stage))
	var lost *ColorError
	if errors.As(err, &lost) {
		lost.Color = r.Flags["color"]
	}
	if err != nil {
		return err
	}
	res.Messages = messages(string(ended.Stderr))
	if t.parts != nil {
		return s.parts(t, stage, res)
	}
	return s.single(t, stage, res)
}

// messages keeps the warnings of gifsicle, without its own name in front.
func messages(stderr string) []string {
	list := []string{}
	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)
		if _, text, ok := strings.Cut(line, "warning: "); ok {
			list = append(list, text)
		}
	}
	return list
}

func readResult(path string) ([]byte, *picture, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4*maxBytes {
		return nil, nil, errPromise
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	p, err := parse(raw)
	if err != nil || !p.fits() {
		return nil, nil, errPromise
	}
	return raw, p, nil
}

// single decodes the one result, and compares it with the request.
func (s *session) single(t task, stage string, res *Result) error {
	raw, p, err := readResult(stage)
	if err != nil {
		return err
	}
	m, err := p.measure(view{})
	if err != nil {
		return errPromise
	}
	res.Facts, res.Bytes = p.facts(m), int64(len(raw))
	res.Files[0].raw, res.Files[0].Bytes = raw, res.Bytes
	if err := t.check(p, res.Facts, m); err != nil {
		return err
	}
	return s.compare(t, m, res)
}

func (s *session) compare(t task, m measured, res *Result) error {
	if t.order == nil {
		return nil
	}
	ok, err := same(s.list, t.order, t.view, m, t.join)
	if err != nil {
		return &ImageError{s.names[0]}
	}
	res.SameFrames = &ok
	return nil
}

func (s *session) suffix(t task, n int) string {
	if name := s.list[0].frames[n].name; t.byName && name != "" {
		return name
	}
	// gifsicle gives each number the width of the last one, and at least 3 digits.
	return fmt.Sprintf("%0*d", max(3, len(strconv.Itoa(len(s.list[0].frames)-1))), n)
}

// partPath puts the number or the name of a frame before the extension.
func (s *session) partPath(t task, path string, n int) string {
	dir, base := filepath.Split(path)
	ext := filepath.Ext(base)
	return dir + strings.TrimSuffix(base, ext) + "-" + s.suffix(t, n) + ext
}

// parts decodes one file for each frame. gifsicle must have made these files and no other.
func (s *session) parts(t task, stage string, res *Result) error {
	made, err := filepath.Glob(stage + ".*")
	if err != nil || len(made) != len(t.parts) {
		return errPromise
	}
	all := measured{colors: map[paint]bool{}}
	joined := &picture{loop: -1}
	for i, n := range t.parts {
		f := &res.Files[i]
		raw, p, err := readResult(stage + "." + s.suffix(t, n))
		if err != nil {
			return err
		}
		m, err := p.measure(view{})
		if err != nil || len(p.frames) != 1 {
			return errPromise
		}
		f.raw, f.Bytes = raw, int64(len(raw))
		res.Bytes += f.Bytes
		all.shown, all.clear = append(all.shown, m.shown...), all.clear || m.clear
		for c := range m.colors {
			all.colors[c] = true
		}
		w, h := p.canvas()
		joined.width, joined.height = max(joined.width, w), max(joined.height, h)
		joined.table, joined.comments, joined.extensions = p.table, joined.comments+p.comments, joined.extensions+p.extensions
		joined.frames = append(joined.frames, p.frames[0])
		t.order = append(t.order, place{0, n})
	}
	res.Facts = joined.facts(all)
	return s.compare(t, all, res)
}
