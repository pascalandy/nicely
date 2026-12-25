package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Result describes one published file, or the plan of a dry run.
type Result struct {
	Path string
	Media
	Bytes    int64
	Replaces bool
	WebM     bool
	// Frames counts the frames of the output, and Content their bytes as stored.
	Frames, Content int64
	// Applied counts the settings that the output shows.
	Applied  int
	Warnings []string
	// Planned counts the tracks that the output will hold.
	Planned int
	// stored holds the element of the chapters.
	stored []byte
}

// Write makes one file in a private folder, checks it, then publishes it.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	res := Result{Path: r.Output, WebM: r.webm()}
	changes, err := r.check()
	if err != nil {
		return res, err
	}
	// The caller allows the replacement of the output as it is now, so its state is taken before any call.
	was, err := lstat(r.Output)
	if err != nil {
		return res, invalid("output", "%s", err)
	}
	// A missing program leads the question about an occupied output.
	if err := c.check(ctx, call); err != nil {
		return res, err
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); errors.Is(err, fs.ErrExist) {
		return res, &OverwriteRequiredError{r.Output}
	} else if err != nil {
		return res, invalid("output", "%s", err)
	}
	res.Replaces = was != nil
	p, err := c.prepare(ctx, call, r, changes)
	defer p.files.close()
	if err != nil {
		return res, err
	}
	res.Planned = len(p.tracks)
	if r.DryRun {
		res.Warnings, err = c.rehearse(ctx, call, p)
		return res, p.files.named(err)
	}
	produce := func(stage string) error {
		if res.Warnings, err = c.mux(ctx, call, r.Inputs[0], stage, p.args); err != nil {
			return err
		}
		if res.Media, err = c.identify(ctx, call, stage); err != nil {
			return errors.Join(errShape, err)
		}
		res.Applied, err = p.verify(res.Media)
		return err
	}
	res.Bytes, err = out.Publish(produce, func(file io.Reader) error {
		if err := res.verify(file, false); err != nil {
			return err
		}
		if err := res.chapters(r); err != nil {
			return err
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		return changed(r.Output, r.Force, was)
	})
	return res, mapOutput(r.Output, p.files.named(err))
}

// rehearse gives the same refusals as the run, because mkvmerge reads every input and writes to the null device.
func (c Client) rehearse(ctx context.Context, call provider.Call, p plan) ([]string, error) {
	warnings, err := c.mux(ctx, call, p.source[0].path, os.DevNull, p.args)
	return slices.DeleteFunc(warnings, func(line string) bool {
		// mkvmerge cannot read its first element back from the null device.
		return strings.HasPrefix(line, "Updating the 'document type version'")
	}), err
}

// verify reads the settings back from the output, and counts them.
func (p plan) verify(m Media) (int, error) {
	if m.Container.Type != "Matroska" || len(m.Tracks) != len(p.tracks) {
		return 0, errShape
	}
	for i, t := range p.tracks {
		if m.Tracks[i].Type != t.Type {
			return 0, errShape
		}
		if in := p.source[t.file]; in.declared > 0 && !p.retimed(t) {
			// mkvmerge ends a cut FLAC file early without a word.
			length := m.Tracks[i].text("tag_duration")
			if length != "" && time.Duration(nanoseconds(length))+10*time.Millisecond < in.declared {
				return 0, refused(CodeDamagedInput, "damaged", in.path, "%s", errCut)
			}
		}
	}
	applied := 0
	for _, seen := range p.settings {
		if !seen(m) {
			return 0, errShape
		}
		applied++
	}
	for _, ch := range p.changes {
		at := slices.IndexFunc(p.tracks, func(t planned) bool { return t.file == ch.file && t.ID == ch.track })
		if ch.flag == "track-tags" {
			if !slices.ContainsFunc(m.TrackTags, func(e entries) bool { return e.Track != nil && *e.Track == m.Tracks[at].ID && e.Entries > 0 }) {
				return 0, errShape
			}
			applied++
			continue
		}
		if ch.seen == nil {
			continue
		}
		if !ch.seen(m.Tracks[at], ch.value) {
			return 0, errShape
		}
		applied++
	}
	return applied, nil
}

// retimed tells whether the call can change the length of a track.
func (p plan) retimed(t planned) bool {
	return slices.Contains(p.args, "--stop-after-video-ends") || slices.ContainsFunc(p.changes, func(c change) bool {
		return c.file == t.file && c.track == t.ID && (c.flag == "sync" || c.flag == "timestamps" || c.flag == "default-duration")
	})
}

// verify reads the whole file, and compares its frames with the statistics that mkvmerge wrote.
// A part of a film can hold no frame of a track.
func (res *Result) verify(file io.Reader, part bool) error {
	found, err := readMatroska(file)
	if err != nil {
		return errors.Join(errShape, err)
	}
	if want := map[bool]string{true: "webm", false: "matroska"}[res.WebM]; found.docType != want {
		return errShape
	}
	res.Frames, res.Content, res.stored = 0, 0, found.chapters
	for _, t := range res.Tracks {
		number := uint64(t.number("number"))
		frames := found.frames[number]
		if stated := t.text("tag_number_of_frames"); stated != "" && stated != strconv.FormatInt(frames, 10) {
			return errShape
		}
		if frames == 0 && !part && (t.Type == video || t.Type == audio) {
			return refused(CodeNoContent, "empty-track", res.Path, "track %d of the output is empty", t.ID)
		}
		res.Frames += frames
		res.Content += found.content[number]
	}
	if res.Frames == 0 {
		return refused(CodeNoContent, map[bool]string{true: "split-key", false: "empty-track"}[part], res.Path, "the output is empty")
	}
	return nil
}

// chapters looks for the name and the language that the call gives to chapters, because -J shows neither.
func (res *Result) chapters(r Request) error {
	if name := r.Flags["chapter-name"]; name != "" {
		for _, text := range variable.Split(name, -1) {
			if !bytes.Contains(res.stored, []byte(text)) {
				return errShape
			}
		}
		res.Applied++
	}
	// mkvmerge shortens some languages, such as fre, so an absent one proves nothing.
	if language := r.Flags["chapter-language"]; language != "" && bytes.Contains(res.stored, []byte(language)) {
		res.Applied++
	}
	return nil
}

// variable finds what mkvmerge replaces in the name of a chapter.
var variable = regexp.MustCompile("<[^>]*>")

func lstat(path string) (fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

// changed tells whether another program wrote the output since the start of the work.
// Without --force, the publication itself refuses an output that exists.
func changed(path string, force bool, was fs.FileInfo) error {
	now, err := lstat(path)
	if err != nil {
		return err
	}
	if !force || was == nil && now == nil {
		return nil
	}
	if was == nil || now == nil || !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime()) {
		return errChanged
	}
	return nil
}
