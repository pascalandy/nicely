package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image/gif"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Request describes one call that writes images. Confirm asks before it replaces a file, and is nil without a terminal.
type Request struct {
	Verb, Output  string
	Inputs        []string
	Flags         map[string]string
	DryRun, Force bool
	Confirm       func(path string) error
}

// File is one image, published or planned.
type File struct {
	Image
	Path        string
	Frames      int
	Bytes       int64
	Replaces    bool
	Lossless    bool
	Delay, Loop int
	was         fs.FileInfo
	ref, format string
	encode      []string
	private     string
	// raw is the exact size of a file of bare pixels, and 0 for an image.
	raw int64
}

// Result holds the files in the order of the call. Published counts those that reached their path.
type Result struct {
	Files     []File
	Published int
}

// Write makes every image privately, checks each one, then publishes them. A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	plan, ok := plans[r.Verb]
	if !ok {
		return Result{}, errors.New("unknown verb")
	}
	job, err := plan(r)
	if err != nil {
		return Result{}, err
	}
	for _, path := range job.read {
		if err := checkInput(path); err != nil {
			return Result{}, err
		}
	}
	if err := r.reserve(job.read, job.files); err != nil {
		return Result{}, err
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return Result{}, err
	}
	defer done()
	if job.expand != nil {
		if job.files, err = job.expand(s); err != nil {
			return Result{}, err
		}
		if err := r.reserve(job.read, job.files); err != nil {
			return Result{}, err
		}
	}
	for i := range job.files {
		job.files[i].ref = s.path(".miff")
	}
	if err := job.draw(s, job.files); err != nil {
		return Result{}, err
	}
	for i := range job.files {
		if err := s.finish(&job.files[i]); err != nil {
			return Result{}, err
		}
	}
	res := Result{Files: job.files}
	if r.DryRun {
		return res, nil
	}
	for i := range res.Files {
		if err := res.Files[i].publish(); err != nil {
			return res, err
		}
		res.Published++
	}
	return res, nil
}

// reserve checks each output before any work, so a refusal leaves nothing half done.
func (r Request) reserve(read []string, files []File) error {
	inPlace := r.Flags["in-place"] == "true"
	for i := range files {
		f := &files[i]
		for j, path := range read {
			if inPlace && i == j {
				continue
			}
			if err := platform.CheckDistinctPaths(path, f.Path); err != nil {
				return invalid("output", "%s", err)
			}
		}
		for _, other := range files[:i] {
			if err := platform.CheckDistinctPaths(other.Path, f.Path); err != nil {
				return invalid("twice", "two images would take the path %s", f.Path)
			}
		}
	}
	for i := range files {
		if err := r.allow(&files[i]); err != nil {
			return err
		}
	}
	return nil
}

func (r Request) allow(f *File) error {
	err := platform.FileOutput{Path: f.Path}.Check()
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrExist):
		return invalid("output", "%s", err)
	case !r.Force && (r.DryRun || r.Confirm == nil):
		return &OverwriteRequiredError{f.Path}
	}
	if f.was, err = os.Lstat(f.Path); err != nil {
		return &ConflictError{f.Path}
	}
	if !r.Force {
		if err := r.Confirm(f.Path); err != nil {
			return err
		}
	}
	f.Replaces = true
	return nil
}

// several lists the output formats that hold several frames.
var several = []string{"GIF", "TIFF", "WEBP"}

// finish writes the file format from the exact result of magick, then decodes the file and compares both.
func (s *session) finish(f *File) error {
	if f.raw > 0 {
		return f.finishRaw()
	}
	want, err := s.probe("MIFF", f.ref)
	if err != nil {
		return err
	}
	if len(want.frames) > 1 && !slices.Contains(several, f.format) {
		return invalid("frames", "the result has %d frames", len(want.frames))
	}
	f.private = s.path("")
	// magick conjure puts the path of its private script into this attribute, and a PNG file would keep it.
	args := append([]string{want.arg, "+set", "filename", "+repage"}, f.encode...)
	if _, err := s.magick(append(args, f.format+":"+f.private)...); err != nil {
		return err
	}
	data, err := os.ReadFile(f.private)
	if err != nil {
		return err
	}
	if bytes.Contains(data, []byte(s.dir)) {
		return drift("a private path in the file")
	}
	got, err := s.probe(f.format, f.private)
	if err != nil {
		return err
	}
	if len(got.frames) != len(want.frames) {
		return drift("another number of frames")
	}
	for i, frame := range got.frames {
		if frame.Width != want.frames[i].Width || frame.Height != want.frames[i].Height {
			return drift("another size")
		}
	}
	if f.Lossless, err = s.samePixels(got, want); err != nil {
		return err
	}
	f.Image, f.Frames, f.Bytes = got.frames[0], len(got.frames), int64(len(data))
	return f.readTiming(data)
}

// samePixels compares the signatures. When they differ, it compares both pictures again in one layout: whole 16-bit
// values of red, green, blue, and alpha. The exact result can hold fractions, and a file can add or drop channels.
func (s *session) samePixels(a, b *picture) (bool, error) {
	equal := func(x, y Image) bool { return x.Signature == y.Signature }
	if slices.EqualFunc(a.frames, b.frames, equal) {
		return true, nil
	}
	var both [2]*picture
	for i, p := range []*picture{a, b} {
		plain := s.path("")
		if _, err := s.magick(p.arg, "-colorspace", "sRGB", "-type", "TrueColorAlpha", "-depth", "16", "PAM:"+plain); err != nil {
			return false, err
		}
		var err error
		if both[i], err = s.probe("PAM", plain); err != nil {
			return false, err
		}
	}
	return slices.EqualFunc(both[0].frames, both[1].frames, equal), nil
}

func (f *File) finishRaw() error {
	size, err := fileSize(f.ref)
	if err != nil {
		return err
	}
	if size != f.raw {
		return drift("another number of pixels")
	}
	f.private, f.Bytes = f.ref, size
	return nil
}

// loopAt is the place of the loop count in an animated WebP file, whose ANIM chunk follows its VP8X chunk.
const loopAt = 42

// readTiming gives the time of the first frame in hundredths of a second, and how often the animation plays. 0 is forever.
func (f *File) readTiming(data []byte) error {
	switch {
	case f.Frames < 2:
	case f.format == "GIF":
		all, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil || len(all.Delay) != f.Frames {
			return drift("GIF timing")
		}
		// A GIF file counts the repetitions after the first time, and -1 stands for none.
		if f.Delay, f.Loop = all.Delay[0], all.LoopCount; f.Loop != 0 {
			f.Loop = max(f.Loop, 0) + 1
		}
	case f.format == "WEBP":
		if len(data) < loopAt+2 || string(data[30:34]) != "ANIM" {
			return drift("WebP timing")
		}
		// A WebP file counts in thousandths of a second.
		f.Delay, f.Loop = f.ticks/10, int(binary.LittleEndian.Uint16(data[loopAt:]))
	}
	return nil
}

// unchanged reports whether a file to replace is still the one that the caller allowed to replace.
func (f *File) unchanged() bool {
	if f.was == nil {
		return true
	}
	now, err := os.Lstat(f.Path)
	return err == nil && os.SameFile(f.was, now) && f.was.Mode() == now.Mode() && f.was.Size() == now.Size() && f.was.ModTime().Equal(now.ModTime())
}

// publish copies the checked file to its path. The copy must equal the checked bytes.
func (f *File) publish() error {
	data, err := os.ReadFile(f.private)
	if err != nil {
		return err
	}
	_, err = platform.FileOutput{Path: f.Path, Replace: f.Replaces}.Publish(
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
		return &ConflictError{f.Path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{f.Path}
	}
	return err
}
