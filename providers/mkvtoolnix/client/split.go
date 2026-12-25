package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	timeText  = `(\d+:\d{2}:\d{2}(\.\d{1,9})?|\d+(\.\d+)?s)`
	rangeText = `\+?(%[1]s)?-(%[1]s)?`
)

// splitModes maps each flag that chooses where to split to its form. The caller gives exactly one.
var splitModes = []struct {
	flag, prefix string
	form         *regexp.Regexp
}{
	{"size", "size:", regexp.MustCompile(`^0*[1-9]\d*[kmgKMG]?$`)},
	{"duration", "duration:", regexp.MustCompile(`^` + timeText + `$`)},
	{"at", "timestamps:", listOf(timeText)},
	{"parts", "parts:", listOf(fmt.Sprintf(rangeText, timeText))},
	{"frames", "frames:", listOf(`\d+`)},
	{"frame-parts", "parts-frames:", listOf(fmt.Sprintf(rangeText, `\d+`))},
	{"chapters", "chapters:", regexp.MustCompile(`^(all|\d+(,\d+)*)$`)},
}

func listOf(item string) *regexp.Regexp { return regexp.MustCompile(`^` + item + `(,` + item + `)*$`) }

// nanoseconds reads HH:MM:SS.n or a number of seconds, in a form that a pattern already checked.
func nanoseconds(text string) int64 {
	if seconds, found := strings.CutSuffix(text, "s"); found {
		value, _ := strconv.ParseFloat(seconds, 64)
		return int64(value * 1e9)
	}
	parts := strings.Split(text, ":")
	hours, _ := strconv.ParseInt(parts[0], 10, 32)
	minutes, _ := strconv.ParseInt(parts[1], 10, 32)
	value, _ := strconv.ParseFloat(parts[2], 64)
	return hours*int64(time.Hour) + minutes*int64(time.Minute) + int64(value*1e9)
}

// where gives the argument of --split, and refuses points that are not in order.
func where(flags map[string]string) (mode, argument string, points []int64, err error) {
	for _, m := range splitModes {
		text, set := flags[m.flag]
		if !set {
			continue
		}
		if mode != "" {
			return "", "", nil, invalid("split-mode", "--%s, --%s", mode, m.flag)
		}
		if !m.form.MatchString(text) {
			return "", "", nil, invalid("split-"+m.flag, "--%s %s", m.flag, text)
		}
		mode, argument = m.flag, m.prefix+text
		if points, err = splitPoints(mode, text); err != nil {
			return "", "", nil, err
		}
	}
	if mode == "" {
		return "", "", nil, invalid("split-mode", "no split point")
	}
	return mode, argument, points, nil
}

// splitPoints gives the start of each new part after the first one.
func splitPoints(mode, text string) ([]int64, error) {
	if mode == "size" || text == "all" {
		return nil, nil
	}
	read := nanoseconds
	if mode == "frames" || mode == "frame-parts" || mode == "chapters" {
		read = func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	}
	var starts []int64
	last := int64(0)
	for i, item := range strings.Split(text, ",") {
		start, end, ranged := strings.Cut(strings.TrimPrefix(item, "+"), "-")
		at := last
		if start != "" {
			at = read(start)
		}
		// A range can start where the last one ends. A single point must pass the last one.
		if at < last || !ranged && at == last {
			return nil, invalid("split-"+mode, "--%s %s", mode, text)
		}
		last = at
		if ranged && end != "" {
			if last = read(end); last <= at {
				return nil, invalid("split-"+mode, "--%s %s", mode, text)
			}
		} else if ranged && i < strings.Count(text, ",") {
			return nil, invalid("split-"+mode, "--%s %s", mode, text)
		}
		starts = append(starts, at)
	}
	return starts, nil
}

// reachable refuses a point after the end of the input, for which mkvmerge writes fewer files without a word.
func (m Media) reachable(mode, text string, points []int64, path string) error {
	last := int64(0)
	if len(points) > 0 {
		last = points[len(points)-1]
	}
	length, frames := m.Container.Properties.Duration, m.videoFrames()
	for _, t := range m.Tracks {
		if t.Codec == "FLAC" {
			return refused(CodeIncompatible, "split-codec", path, "track %d is FLAC", t.ID)
		}
	}
	switch mode {
	case "at", "parts", "duration":
		if length > 0 && last >= length {
			return refused(CodeNoContent, "split-end", path, "--%s %s", mode, text)
		}
	case "frames", "frame-parts":
		if m.Count(video) == 0 {
			return refused(CodeNoContent, "split-video", path, "--%s %s", mode, text)
		}
		if frames > 0 && last >= frames {
			return refused(CodeNoContent, "split-end", path, "--%s %s", mode, text)
		}
	case "chapters":
		if m.ChapterCount() == 0 || last > int64(m.ChapterCount()) {
			return refused(CodeNoContent, "split-chapters", path, "--%s %s", mode, text)
		}
	}
	return nil
}

// Split writes the parts of one file as <output>-001, <output>-002, and so on.
func (c Client) Split(ctx context.Context, call provider.Call, r Request) ([]Result, []string, error) {
	mode, argument, points, err := where(r.Flags)
	if err != nil {
		return nil, nil, err
	}
	if folder, _ := filepath.Split(r.Output); strings.Contains(folder, "%") {
		// mkvmerge fills each % of the whole path, also in the name of a folder.
		return nil, nil, invalid("split-folder", "%s", r.Output)
	}
	muxing := Request{Verb: r.Verb, Output: r.Output, Inputs: r.Inputs, DryRun: r.DryRun}
	// The parts have other names than the output, so movie.mkv can give movie-001.mkv.
	if _, err := (Request{Inputs: r.Inputs}).check(); err != nil {
		return nil, nil, err
	}
	old, err := parts(r.Output)
	if err != nil || !utf8.ValidString(r.Output) {
		return nil, nil, invalid("output", "%q: %v", r.Output, err)
	}
	was := map[string]fs.FileInfo{}
	for _, path := range old {
		// The caller allows the replacement of the parts as they are now.
		if was[path], err = lstat(path); err != nil {
			return nil, nil, invalid("output", "%s", err)
		}
		if err := platform.CheckDistinctPaths(r.Inputs[0], path); err != nil {
			return nil, nil, invalid("output", "%s", err)
		}
	}
	if err := c.check(ctx, call); err != nil {
		return nil, nil, err
	}
	if len(old) > 0 && !r.Force {
		return nil, nil, &OverwriteRequiredError{old[0]}
	}
	p, err := c.prepare(ctx, call, muxing, nil)
	defer p.files.close()
	if err != nil {
		return nil, nil, err
	}
	if err := p.source[0].reachable(mode, r.Flags[mode], points, r.Inputs[0]); err != nil {
		return nil, nil, err
	}
	if r.DryRun {
		warnings, err := c.rehearse(ctx, call, p)
		return []Result{{Path: r.Output, Replaces: len(old) > 0, Planned: len(p.tracks), Warnings: warnings}}, warnings, err
	}
	return c.cut(ctx, call, r, was, append([]string{"--split", argument}, p.args...))
}

// cut makes every part in a private folder beside the output, and publishes them once all of them are there.
func (c Client) cut(ctx context.Context, call provider.Call, r Request, was map[string]fs.FileInfo, args []string) ([]Result, []string, error) {
	folder, _ := filepath.Split(r.Output)
	stage, err := os.MkdirTemp(folder+".", ".ncly-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if r.on("link") {
		args = append([]string{"--link"}, args...)
	}
	// mkvmerge fills each % of a name, so the private one never holds the text of the caller.
	name := "part.mkv"
	if r.webm() {
		name = "part.webm"
	}
	warnings, err := c.mux(ctx, call, r.Inputs[0], stage+"/"+name, args)
	if err != nil {
		return nil, nil, err
	}
	made, err := parts(stage + "/" + name)
	if err != nil {
		return nil, nil, err
	}
	// One output without a split has no number.
	if _, err := os.Lstat(stage + "/" + name); err == nil {
		made = append(made, stage+"/"+name)
	}
	if len(made) == 0 {
		return nil, nil, refused(CodeNoContent, "split-end", r.Inputs[0], "no part")
	}
	results := make([]Result, len(made))
	for i, path := range made {
		if results[i], err = c.examine(ctx, call, path, partName(r.Output, i+1), r.webm()); err != nil {
			return nil, nil, err
		}
	}
	for _, res := range results {
		if err := changed(res.Path, r.Force, was[res.Path]); err != nil {
			return nil, nil, mapOutput(res.Path, err)
		}
	}
	for i, path := range made {
		out := platform.FileOutput{Path: results[i].Path, Replace: r.Force}
		results[i].Bytes, err = out.Publish(func(to string) error { return os.Rename(path, to) },
			func(file io.Reader) error {
				return errors.Join(results[i].verify(file, true), changed(results[i].Path, r.Force, was[results[i].Path]))
			})
		if err != nil {
			err = mapOutput(results[i].Path, err)
			var occupied *OverwriteRequiredError
			// The first parts are out, so this is a conflict and never a question.
			if errors.As(err, &occupied) {
				err = &ConflictError{occupied.Path}
			}
			return nil, nil, err
		}
	}
	return results, warnings, nil
}

// examine checks a whole part, so no part goes out when a later one is refused.
func (c Client) examine(ctx context.Context, call provider.Call, path, name string, webm bool) (Result, error) {
	m, err := c.identify(ctx, call, path)
	if err != nil {
		return Result{}, errors.Join(errShape, err)
	}
	res := Result{Path: name, Media: m, WebM: webm}
	f, err := os.Open(path)
	if err != nil {
		return res, err
	}
	defer func() { _ = f.Close() }()
	return res, res.verify(f, true)
}

func partName(output string, n int) string {
	ext := filepath.Ext(output)
	return fmt.Sprintf("%s-%03d%s", strings.TrimSuffix(output, ext), n, ext)
}

// parts lists the numbered files of an output that exist, in order.
func parts(output string) ([]string, error) {
	folder, name := filepath.Split(output)
	if name == "" || name == "." || name == ".." {
		return nil, fs.ErrInvalid
	}
	entries, err := os.ReadDir(folder + ".")
	if err != nil {
		return nil, err
	}
	ext := filepath.Ext(name)
	form := regexp.MustCompile(`^` + regexp.QuoteMeta(strings.TrimSuffix(name, ext)) + `-(\d{3,})` + regexp.QuoteMeta(ext) + `$`)
	found := map[int]string{}
	for _, e := range entries {
		if match := form.FindStringSubmatch(e.Name()); match != nil {
			n, _ := strconv.Atoi(match[1])
			found[n] = folder + e.Name()
		}
	}
	var list []string
	numbers := make([]int, 0, len(found))
	for n := range found {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	for _, n := range numbers {
		list = append(list, found[n])
	}
	return list, nil
}
