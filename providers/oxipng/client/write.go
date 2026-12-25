package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Place says where the results of a call go.
type Place int

const (
	ToFile Place = iota
	InPlace
	ToFolder
)

// Request describes one call. Confirm asks before it replaces a file, and is nil without a terminal.
type Request struct {
	Options
	Place          Place
	Inputs         []string
	Output, Suffix string
	Recursive      bool
	DryRun, Force  bool
	Confirm        func(path string) error
}

// File is one result, published or planned. Err says why it did not reach its path.
type File struct {
	Input, Output        string
	Before, After        int64
	Width, Height, Depth int
	Interlaced, Animated bool
	Frames               int
	Metadata, Removed    []string
	Changed, Lossless    bool
	Replaces             bool
	Err                  error
	was                  fs.FileInfo
}

func (r Request) sources() ([]source, error) {
	paths, err := expand(r.Inputs, r.Recursive)
	if err != nil {
		return nil, err
	}
	return inspect(paths)
}

// Write makes and checks every result privately, then publishes them. A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) ([]File, error) {
	inputs, err := r.sources()
	if err != nil {
		return nil, err
	}
	files, err := r.plan(inputs)
	if err != nil {
		return nil, err
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, err
	}
	defer done()
	if err := s.produce(r, inputs, files); err != nil {
		return nil, err
	}
	if r.DryRun {
		return files, nil
	}
	for i := range files {
		// As oxipng does, a replacement leaves a file alone when it cannot be improved.
		if r.Place == InPlace && !files[i].Changed {
			continue
		}
		files[i].Err = files[i].publish(s.path("out", i))
	}
	return files, nil
}

// plan names each output and checks it before any work, so a refusal leaves nothing half done.
func (r Request) plan(inputs []source) ([]File, error) {
	if strings.ContainsAny(r.Suffix, "/\x00") || len(r.Suffix) > 64 {
		return nil, invalid("suffix", "--suffix takes at most 64 bytes without a slash")
	}
	if r.Place == ToFolder && r.Output == "" {
		return nil, invalid("output", "--output-dir is empty")
	}
	files, names := make([]File, len(inputs)), map[string]bool{}
	for i, in := range inputs {
		f := &files[i]
		f.Input, f.Output = in.path, r.Output
		switch r.Place {
		case InPlace:
			f.Output = in.path
		case ToFolder:
			base := filepath.Base(in.path)
			ext := filepath.Ext(base)
			name := strings.TrimSuffix(base, ext) + r.Suffix + ext
			f.Output = strings.TrimRight(r.Output, "/") + "/" + name
			// Some file systems ignore the case of a name.
			if names[strings.ToLower(name)] {
				return nil, invalid("collision", "two results would take the name %s", name)
			}
			names[strings.ToLower(name)] = true
		}
		if err := r.apart(inputs, f.Output); err != nil {
			return nil, err
		}
	}
	for i := range files {
		if err := r.allow(&files[i]); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// apart refuses an output that is an input, unless the call replaces its inputs.
func (r Request) apart(inputs []source, output string) error {
	if r.Place == InPlace {
		return nil
	}
	info, err := os.Stat(output)
	if err != nil {
		return nil
	}
	for _, in := range inputs {
		if os.SameFile(in.was, info) {
			return invalid("same", "the output %s is an input", output)
		}
	}
	return nil
}

func (r Request) allow(f *File) error {
	err := platform.FileOutput{Path: f.Output}.Check()
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, f.Output}
	case !errors.Is(err, fs.ErrExist):
		return invalid("output", "%s", err)
	case !r.Force && (r.DryRun || r.Confirm == nil):
		return &PathError{contract.ConfirmationRequired, f.Output}
	}
	if f.was, err = os.Lstat(f.Output); err != nil {
		return &PathError{CodeOutputConflict, f.Output}
	}
	if !r.Force {
		if err := r.Confirm(f.Output); err != nil {
			return err
		}
	}
	f.Replaces = true
	return nil
}

// produce runs oxipng in the way that the call names: --out, --dir, or in place on a second private copy.
func (s *session) produce(r Request, inputs []source, files []File) error {
	for i := range inputs {
		if err := s.load(&inputs[i], s.path("in", i), r.Options); err != nil {
			return err
		}
	}
	folder, args := "in", r.args()
	switch r.Place {
	case ToFile:
		args = append(args, "--out", s.path("out", 0))
	case ToFolder:
		args = append(args, "--dir", filepath.Join(s.dir, "out"))
	case InPlace:
		folder = "out"
		for i := range inputs {
			data, err := os.ReadFile(s.path("in", i))
			if err != nil {
				return err
			}
			if err := os.WriteFile(s.path("out", i), data, 0o600); err != nil {
				return err
			}
		}
	}
	sizes, err := s.run(inputs, folder, args)
	if err != nil {
		return err
	}
	for i := range files {
		if err := s.verify(&files[i], i, sizes[i], r.Options); err != nil {
			return err
		}
	}
	if s.ctx.Err() != nil {
		return s.check()
	}
	return nil
}

// verify decodes the input and the result, and compares every frame, setting, and chunk with the request.
func (s *session) verify(f *File, i int, size int64, o Options) error {
	source, err := os.ReadFile(s.path("in", i))
	if err != nil {
		return err
	}
	result, err := os.ReadFile(s.path("out", i))
	if err != nil {
		return drift("no result file")
	}
	before, err := read(source, o.Fix, o.MaxRawSize)
	if err != nil {
		return err
	}
	after, err := read(result, false, o.MaxRawSize)
	if err != nil || int64(len(result)) != size {
		return drift("a damaged result")
	}
	if err := o.promised(before, after); err != nil {
		return err
	}
	o.Scale16 = o.Scale16 && before.depth == 16
	f.Lossless = true
	for n := range after.frames {
		a, err := before.decode(n)
		if err != nil {
			return err
		}
		b, err := after.decode(n)
		if err != nil {
			return err
		}
		same, close := compare(a, b, o)
		if !close || !bytes.Equal(before.frames[n].control, after.frames[n].control) && after.animated {
			return &DamageError{f.Input}
		}
		f.Lossless = f.Lossless && same
	}
	f.Lossless = f.Lossless && before.animated == after.animated
	f.Before, f.After, f.Changed = int64(len(source)), size, !bytes.Equal(source, result)
	f.Width, f.Height, f.Depth, f.Interlaced = after.width, after.height, after.depth, after.interlaced
	f.Animated, f.Frames, f.Metadata, f.Removed = after.animated, len(after.frames), after.metadata, missing(before, after)
	return nil
}

// missing lists the metadata chunks that only the input holds.
func missing(before, after *picture) []string {
	return slices.DeleteFunc(slices.Clone(before.metadata), func(name string) bool { return slices.Contains(after.metadata, name) })
}

// promised checks what the flags of the call ask, because oxipng exits 0 when it skips a setting.
func (o Options) promised(before, after *picture) error {
	animated := before.animated && o.Strip != "all"
	if after.animated != animated || animated && (len(after.frames) != len(before.frames) || !bytes.Equal(after.plays, before.plays)) {
		return drift("another animation")
	}
	interlaced := o.Interlace == "on"
	if o.Interlace == "keep" || animated {
		interlaced = before.interlaced
	}
	// Without --interlace, oxipng leaves the interlacing when its removal makes the file larger.
	if after.interlaced != interlaced && (o.Interlace != "" || !before.interlaced) {
		return drift("another interlacing")
	}
	if o.Scale16 && after.depth == 16 {
		return drift("another depth")
	}
	for _, name := range after.metadata {
		if !o.allows(name) {
			return drift("a chunk that the call removes")
		}
	}
	for _, c := range before.extra {
		if !o.allows(c.name) || slices.Contains(fragile, c.name) {
			continue
		}
		// oxipng compresses a color profile again, and with --strip or --keep it drops one that an sRGB chunk repeats.
		if c.name == "iCCP" && (slices.Contains(after.metadata, c.name) || slices.Contains(after.metadata, "sRGB")) {
			continue
		}
		if !slices.ContainsFunc(after.extra, func(d chunk) bool { return d.name == c.name && bytes.Equal(d.data, c.data) }) {
			return drift("no chunk that the call keeps")
		}
	}
	return nil
}

// unchanged reports whether a file to replace is still the one that the client read.
func (f *File) unchanged() bool {
	if f.was == nil {
		return true
	}
	now, err := os.Lstat(f.Output)
	return err == nil && os.SameFile(f.was, now) && f.was.Mode() == now.Mode() && f.was.Size() == now.Size() && f.was.ModTime().Equal(now.ModTime())
}

// publish copies the checked result to its path. The copy must equal the checked bytes.
func (f *File) publish(private string) error {
	data, err := os.ReadFile(private)
	if err != nil {
		return err
	}
	_, err = platform.FileOutput{Path: f.Output, Replace: f.Replaces}.Publish(
		func(stage string) error { return os.WriteFile(stage, data, 0o600) },
		func(r io.Reader) error {
			copied, err := io.ReadAll(r)
			if err == nil && !bytes.Equal(copied, data) {
				err = io.ErrUnexpectedEOF
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && !f.unchanged() {
				err = platform.ErrOutputChanged
			}
			return err
		})
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &PathError{CodeOutputConflict, f.Output}
	case errors.Is(err, fs.ErrExist):
		return &PathError{contract.ConfirmationRequired, f.Output}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, f.Output}
	}
	return err
}
