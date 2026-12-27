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
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Split writes the parts of one file as <output>-001, <output>-002, and so on.
func (c Client) Split(ctx context.Context, call provider.Call, r Request) ([]Result, []string, error) {
	mode, argument, starts, err := where(r.Flags)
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
		if was[path], err = lstat(path); err == nil {
			err = platform.FileOutput{Path: path, Replace: true}.Check()
		}
		if err != nil {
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
	if err := p.source[0].reachable(mode, r.Flags[mode], starts, r.Inputs[0]); err != nil {
		return nil, nil, err
	}
	points := r.Flags[mode]
	if mode == "chapters" {
		starts, err := c.chapters(ctx, call, r.Inputs[0], p.source[0].ChapterCount())
		if err != nil {
			return nil, nil, err
		}
		if points = chapterPoints(points, starts); points == "" {
			return nil, nil, refused(CodeNoContent, "split-chapters", r.Inputs[0], "--chapters %s", r.Flags[mode])
		}
		mode, argument = "at", "timestamps:"+points
	}
	if r.DryRun {
		warnings, err := c.rehearse(ctx, call, p)
		return []Result{{Path: r.Output, Replaces: len(old) > 0, Planned: len(p.tracks), Warnings: warnings}}, warnings, err
	}
	asked := asked(mode, points)
	if strings.Contains(argument, "+") {
		// A joined range has no file of its own, so a first pass counts the same ranges as separate files.
		made, _, err := c.make(ctx, call, r, append([]string{"--split", strings.ReplaceAll(argument, "+", "")}, p.args...), asked)
		if err != nil {
			return nil, nil, err
		}
		for i, path := range made.paths {
			if _, err = c.examine(ctx, call, path, partName(r.Output, i+1), r.webm()); err != nil {
				break
			}
		}
		made.close()
		if err != nil {
			return nil, nil, err
		}
		asked = 0
	}
	return c.cut(ctx, call, r, was, append([]string{"--split", argument}, p.args...), asked)
}

// chapters gives the start of each chapter of any input. -J only counts them, so mkvmerge writes them in a private Matroska file.
// The chapters of an Ogg file stand in a track, so a file without tracks loses them, and a whole copy gives them.
func (c Client) chapters(ctx context.Context, call provider.Call, input string, count int) ([]int64, error) {
	stage, err := os.MkdirTemp("", "ncly-mkvtoolnix-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	path := stage + "/chapters.mkv"
	alone := []string{"--no-video", "--no-audio", "--no-subtitles", "--no-buttons", "--no-track-tags", "--no-attachments", "--no-global-tags"}
	for _, options := range [][]string{alone, nil} {
		if _, err := c.mux(ctx, call, input, path, append(options, pathArg(input))); err != nil {
			return nil, err
		}
		found, err := chaptersOf(path)
		if err != nil {
			return nil, err
		}
		if len(found) == count {
			return found, nil
		}
	}
	return nil, errShape
}

func chaptersOf(path string) ([]int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	found, err := readMatroska(f)
	if err != nil {
		return nil, errors.Join(errShape, err)
	}
	return chapterStarts(found.chapters), nil
}

// pieces holds the private parts of one pass, in order.
type pieces struct {
	stage string
	paths []string
}

func (p pieces) close() {
	if p.stage != "" {
		_ = os.RemoveAll(p.stage)
	}
}

// make writes every part in a private folder beside the output. mkvmerge exits 0 when a point or a range holds no key frame
// and gives no part, so it counts them.
func (c Client) make(ctx context.Context, call provider.Call, r Request, args []string, asked int) (made pieces, warnings []string, err error) {
	folder, _ := filepath.Split(r.Output)
	if made.stage, err = os.MkdirTemp(folder+".", ".ncly-"); err != nil {
		return made, nil, err
	}
	defer func() {
		if err != nil {
			made.close()
		}
	}()
	// mkvmerge fills each % of a name, so the private one never holds the text of the caller.
	name := made.stage + "/part.mkv"
	if r.webm() {
		name = made.stage + "/part.webm"
	}
	if warnings, err = c.mux(ctx, call, r.Inputs[0], name, args); err != nil {
		return made, nil, err
	}
	if made.paths, err = parts(name); err != nil {
		return made, nil, err
	}
	// One output without a split has no number.
	if _, err := os.Lstat(name); err == nil {
		made.paths = append(made.paths, name)
	}
	if len(made.paths) < max(asked, 1) {
		return made, nil, refused(CodeNoContent, "split-key", r.Inputs[0], "%d of %d parts", len(made.paths), max(asked, 1))
	}
	return made, warnings, nil
}

// cut makes every part, and publishes them once all of them are there.
func (c Client) cut(ctx context.Context, call provider.Call, r Request, was map[string]fs.FileInfo, args []string, asked int) ([]Result, []string, error) {
	if r.on("link") {
		args = append([]string{"--link"}, args...)
	}
	pieces, warnings, err := c.make(ctx, call, r, args, asked)
	if err != nil {
		return nil, nil, err
	}
	defer pieces.close()
	made := pieces.paths
	results := make([]Result, len(made))
	for i, path := range made {
		if results[i], err = c.examine(ctx, call, path, partName(r.Output, i+1), r.webm()); err != nil {
			return nil, nil, err
		}
	}
	for _, res := range results {
		// Without --force no part existed, so a part that is there now belongs to another program.
		if err := changed(res.Path, true, was[res.Path]); err != nil {
			return nil, nil, mapOutput(res.Path, err)
		}
	}
	for i, path := range made {
		out := platform.FileOutput{Path: results[i].Path, Replace: r.Force}
		// stagedreplace: FileOutput gives this producer a private staging name.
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
		if platform.HasLinks(was[results[i].Path]) {
			for _, next := range results[i+1:] {
				was[next.Path] = platform.AfterReplace(next.Path, was[next.Path], was[results[i].Path])
			}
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
