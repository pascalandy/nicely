package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// MaxPages bounds a batch, because some feeders never report that they are empty.
const MaxPages = 1000

// Request describes the image files of one call.
type Request struct {
	Target
	Output, Format string
	DryRun, Force  bool
	// Confirmed lists the outputs that the user agreed to replace.
	Confirmed []string
	// Count is the number of pages of a batch, or 0 to scan until the feeder is empty.
	Count, Start, Increment int
}

// Page is one published page. Its image and Bytes stay 0 in a dry run.
type Page struct {
	Path   string
	Number int
	Bytes  int64
	Image
}

// Result describes the published pages, or the plan of a dry run.
type Result struct {
	Format   string
	Pages    []Page
	Adjusted []Adjustment
	Replaces bool
	// FeederEmpty reports a batch that ended because no page was left.
	FeederEmpty bool
}

func (r Request) output(path string) platform.FileOutput {
	return platform.FileOutput{Path: path, Replace: r.Force || slices.Contains(r.Confirmed, path)}
}

// checkOutputs reports whether a path is occupied, and lists all those that need consent.
func (r Request) checkOutputs(paths []string) (bool, error) {
	var refused []string
	occupied := false
	for _, path := range paths {
		var exists *OverwriteRequiredError
		if err := mapOutput(path, r.output(path).Check()); errors.As(err, &exists) {
			refused = append(refused, path)
		} else if err != nil {
			return false, invalid("output", path)
		}
		if _, err := os.Lstat(path); err == nil {
			occupied = true
		}
	}
	if refused != nil {
		return false, &OverwriteRequiredError{refused}
	}
	return occupied, nil
}

// prepare makes each check that both modes share, up to the settings of the scanner.
func (c Client) prepare(ctx context.Context, call provider.Call, r Request, paths []string) (*session, Result, error) {
	var res Result
	var ok bool
	if strings.ContainsRune(r.Output, 0) {
		return nil, res, invalid("output", r.Output)
	}
	if res.Format, ok = formatOf(r.Format, filepath.Ext(r.Output)); !ok {
		return nil, res, invalid("format", r.Output)
	}
	if err := r.check(); err != nil {
		return nil, res, err
	}
	var err error
	if res.Replaces, err = r.checkOutputs(paths); err != nil {
		return nil, res, err
	}
	s, _, err := c.connect(ctx, call, r.Target)
	if err != nil {
		return nil, res, err
	}
	if res.Adjusted, err = s.check(ctx, r.Target); err != nil {
		s.close()
		return nil, res, err
	}
	return s, res, nil
}

// snapshot records the state of each output before the scanner starts.
func snapshot(paths []string) []os.FileInfo {
	list := make([]os.FileInfo, len(paths))
	for i, path := range paths {
		list[i], _ = os.Lstat(path)
	}
	return list
}

// unchanged refuses an output that another program wrote since the snapshot. The check of an absent output
// without consent belongs to Publish.
func (r Request) unchanged(path string, before os.FileInfo) error {
	now, err := os.Lstat(path)
	if before == nil {
		if err == nil && r.output(path).Replace {
			return platform.ErrOutputChanged
		}
		return nil
	}
	if err != nil || !platform.Unchanged(now, before) {
		return platform.ErrOutputChanged
	}
	return nil
}

var frameLine = regexp.MustCompile(`^scanning image (?:of size (\d+)x(\d+) pixels|(\d+) pixels wide and variable height) at `)

// frames reads the size that the scanner announced for each page. A height of 0 is unknown.
func frames(stderr []byte) []Image {
	var list []Image
	for _, text := range messages(stderr) {
		if m := frameLine.FindStringSubmatch(text); m != nil {
			width, _ := strconv.Atoi(m[1] + m[3])
			height, _ := strconv.Atoi(m[2])
			list = append(list, Image{Width: width, Height: height})
		}
	}
	return list
}

// verify reads a page, and compares its size with the frame that the scanner announced.
func (p *Page) verify(format string, frame *Image) func(io.Reader) error {
	return func(in io.Reader) error {
		img, err := readImage(format, in)
		if err != nil {
			return err
		}
		if frame != nil && (img.Width != frame.Width || frame.Height != 0 && img.Height != frame.Height) {
			return fmt.Errorf("%w: another size than the scanner announced", errImage)
		}
		p.Image = img
		return nil
	}
}

// Scan writes one page to one file.
func (c Client) Scan(ctx context.Context, call provider.Call, r Request) (Result, error) {
	before := snapshot([]string{r.Output})
	s, res, err := c.prepare(ctx, call, r, []string{r.Output})
	if err != nil {
		return res, err
	}
	defer s.close()
	page := Page{Path: r.Output, Number: 1}
	if !r.DryRun {
		var frame Image
		page.Bytes, err = r.output(r.Output).Publish(func(stage string) error {
			ended, err := s.run(ctx, r.Device, append(r.args(), "-v", "--format="+res.Format, "--output-file="+stage)...)
			if err != nil {
				return err
			}
			if list := frames(ended.Stderr); len(list) == 1 {
				frame = list[0]
				return nil
			}
			return runtimeError("unknown size of the page")
		}, func(in io.Reader) error {
			if err := r.unchanged(r.Output, before[0]); err != nil {
				return err
			}
			return page.verify(res.Format, &frame)(in)
		})
	}
	res.Pages = []Page{page}
	return res, mapOutput(r.Output, err)
}

// path names the page with a number, such as page-001.png for page.png.
func (r Request) path(number int) string {
	ext := filepath.Ext(r.Output)
	return fmt.Sprintf("%s-%03d%s", strings.TrimSuffix(r.Output, ext), number, ext)
}

// Batch writes each page of the feeder to its own numbered file.
func (c Client) Batch(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if _, name := filepath.Split(r.Output); strings.TrimSuffix(name, filepath.Ext(name)) == "" {
		return Result{}, invalid("output", r.Output)
	}
	most := r.Count
	if most == 0 {
		most = MaxPages
	}
	paths := make([]string, most)
	for i := range paths {
		paths[i] = r.path(r.Start + i*r.Increment)
	}
	before := snapshot(paths)
	s, res, err := c.prepare(ctx, call, r, paths)
	if err != nil {
		return res, err
	}
	defer s.close()
	if r.DryRun {
		for i := range r.Count {
			res.Pages = append(res.Pages, Page{Path: paths[i], Number: r.Start + i*r.Increment})
		}
		return res, nil
	}
	folder, _ := filepath.Split(r.Output)
	if folder == "" {
		folder = "./"
	}
	// The private folder lies beside the pages, so each one moves without a second copy.
	dir, err := os.MkdirTemp(folder, ".ncly-")
	if err != nil {
		return res, mapOutput(r.Output, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	// filepath.Join would remove link/.. from the path, which leads elsewhere.
	scanned := func(i int) string { return dir + "/page" + strconv.Itoa(r.Start+i*r.Increment) }
	ended, err := s.start(ctx, append(r.args(), "-v", "--format="+res.Format,
		"--batch="+strings.ReplaceAll(dir+"/page", "%", "%%")+"%d", "--batch-count="+strconv.Itoa(most),
		"--batch-start="+strconv.Itoa(r.Start), "--batch-increment="+strconv.Itoa(r.Increment))...)
	if ctx.Err() != nil {
		return res, err
	}
	stopped, timedOut := err, err != nil
	if !timedOut && ended.Exit != 0 {
		stopped = mapStderr(ended.Stderr, r.Device)
	}
	list, gap := frames(ended.Stderr), false
	for i := range most {
		if _, err := os.Lstat(scanned(i)); err != nil {
			break
		}
		page := Page{Path: paths[i], Number: r.Start + i*r.Increment}
		var frame *Image
		if !timedOut { // A run that timed out gives no frames.
			if i >= len(list) {
				stopped = runtimeError("unknown size of a page")
				break
			}
			frame = &list[i]
		}
		// stagedreplace: FileOutput gives this producer a private staging name.
		page.Bytes, err = r.output(page.Path).Publish(func(stage string) error { return os.Rename(scanned(i), stage) }, func(in io.Reader) error {
			if err := r.unchanged(page.Path, before[i]); err != nil {
				return err
			}
			return page.verify(res.Format, frame)(in)
		})
		if err != nil {
			// The paper of the next pages already went through the scanner, so save them too.
			if !gap {
				stopped, gap = mapOutput(page.Path, err), true
			}
			continue
		}
		if platform.HasLinks(before[i]) {
			for j := i + 1; j < len(before); j++ {
				before[j] = platform.AfterReplace(paths[j], before[j], before[i])
			}
		}
		res.Pages = append(res.Pages, page)
	}
	done := len(res.Pages)
	var typed *Error
	if errors.As(stopped, &typed) && typed.Reason == "no_documents" && r.Count == 0 && done > 0 {
		res.FeederEmpty, stopped = true, nil
	}
	if stopped == nil && done < most && !res.FeederEmpty {
		stopped = runtimeError("fewer pages than requested")
	}
	if stopped != nil && done > 0 {
		stopped = &IncompleteError{Done: done, Last: res.Pages[done-1].Path, Cause: stopped, Gap: gap}
	}
	return res, stopped
}
