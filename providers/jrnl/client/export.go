package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Export selects entries, a format, and a place for them.
type Export struct {
	From           Source
	Filter         Filter
	Format, Output string
}

// Exported reports planned or written files.
type Exported struct {
	Entries   int
	Files     []string
	Bytes     int64
	Overwrite bool
}

// inputs names the files that no output may replace.
func (e Export) inputs() ([]string, error) {
	j, err := pick(e.From.Config, e.From.Journal)
	return []string{e.From.Config, j.Path}, err
}

// staged runs one export into the private folder.
func (c Client) staged(ctx context.Context, e Export, stage string) (*book, string, []Entry, error) {
	b, args, found, err := c.selected(ctx, e.From, e.Filter)
	if err != nil {
		return nil, "", nil, err
	}
	fail := func(err error) (*book, string, []Entry, error) {
		b.close()
		return nil, "", nil, err
	}
	refuse := func(code contract.Code) (*book, string, []Entry, error) {
		return fail(&SubjectError{Code: code, Subject: b.input})
	}
	if len(found) == 0 {
		return refuse(CodeNoEntries)
	}
	for _, entry := range found {
		// jrnl 4.6 stops with a TypeError on a star in XML.
		if e.Format == "xml" && entry.Starred {
			return refuse(CodeStarredXML)
		}
	}
	path := filepath.Join(b.dir, stage)
	if stage == "files" {
		if err := os.Mkdir(path, 0o700); err != nil {
			return fail(&RuntimeError{Err: err})
		}
	}
	if _, err := b.run(ctx, b.config, append(args, "--format", e.Format, "--file", path)...); err != nil {
		return fail(err)
	}
	return b, path, found, nil
}

// Export writes the selected entries to one file.
func (c Client) Export(ctx context.Context, call provider.Call, e Export, w WriteRequest) (Exported, error) {
	check := platform.WatchOutput(e.Output)
	c, err := c.checked(ctx, call)
	if err != nil {
		return Exported{}, err
	}
	inputs, err := e.inputs()
	if err != nil {
		return Exported{}, err
	}
	if err := distinct(e.Output, inputs...); err != nil {
		return Exported{}, err
	}
	out, err := target(e.Output, w.Force)
	if err != nil {
		return Exported{}, err
	}
	b, path, found, err := c.staged(ctx, e, "export")
	if err != nil {
		return Exported{}, err
	}
	defer b.close()
	content, err := os.ReadFile(path)
	if err != nil {
		return Exported{}, &RuntimeError{Err: err}
	}
	if !holds(e.Format, content, found) {
		return Exported{}, errShape
	}
	result := Exported{Entries: len(found), Files: []string{e.Output}, Overwrite: out.was != nil}
	if w.DryRun {
		return result, nil
	}
	if w.Force && check() != nil {
		return Exported{}, outputError(e.Output, platform.ErrOutputChanged)
	}
	result.Bytes, err = out.publish(content)
	return result, err
}

// Split writes one file per selected entry to an existing folder.
// After an error, Files names the files that the call wrote before it stopped.
func (c Client) Split(ctx context.Context, call provider.Call, e Export, w WriteRequest) (Exported, error) {
	before, readErr := platform.OutputEntries(e.Output)
	c, err := c.checked(ctx, call)
	if err != nil {
		return Exported{}, err
	}
	if info, err := os.Stat(e.Output); err != nil || !info.IsDir() {
		return Exported{}, &UsageError{Field: "folder", Detail: "the output is no folder"}
	}
	inputs, err := e.inputs()
	if err != nil {
		return Exported{}, err
	}
	b, path, found, err := c.staged(ctx, e, "files")
	if err != nil {
		return Exported{}, err
	}
	defer b.close()
	contents, names, err := pair(e.Format, path, found)
	if err != nil {
		return Exported{}, err
	}
	places := make([]destination, 0, len(names))
	result := Exported{Entries: len(found), Files: []string{}}
	planned := []string{}
	for _, name := range names {
		file := strings.TrimSuffix(e.Output, "/") + "/" + name
		if err := distinct(file, inputs...); err != nil {
			return Exported{}, err
		}
		place, err := target(file, w.Force)
		if err != nil {
			return Exported{}, err
		}
		if old := before.Find(name); place.was != nil && !w.DryRun && (readErr != nil || old == nil || !platform.Unchanged(old, place.was)) {
			return Exported{}, &SubjectError{Code: CodeOutputConflict, Subject: file}
		}
		result.Overwrite = result.Overwrite || place.was != nil
		places, planned = append(places, place), append(planned, file)
	}
	if w.DryRun {
		result.Files = planned
		return result, nil
	}
	for i, place := range places {
		size, err := place.publish(contents[i])
		if err != nil {
			var broken *RuntimeError
			if i > 0 && !errors.As(err, &broken) {
				// The folder already holds a part, so no refusal with exit 2 fits.
				err = &SubjectError{Code: CodeOutputConflict, Subject: place.Path}
			}
			return result, err
		}
		if platform.HasLinks(place.was) {
			for j := i + 1; j < len(places); j++ {
				next := &places[j]
				next.was = platform.AfterReplace(next.Path, next.was, place.was)
			}
		}
		result.Files = append(result.Files, planned[i])
		result.Bytes += size
	}
	return result, nil
}

// pair matches each file with its own entry. jrnl gives two entries one file when they share a date and a title.
// It cuts a title that is too long for a file name. In YAML, it also loses the line before a line of tags.
func pair(format, folder string, entries []Entry) (contents [][]byte, names []string, err error) {
	files, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil, &RuntimeError{Err: err}
	}
	lossy := &SubjectError{Code: CodeLossyFormat, Subject: format}
	if len(files) != len(entries) {
		return nil, nil, lossy
	}
	used := make([]bool, len(entries))
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(folder, file.Name()))
		if err != nil || !file.Type().IsRegular() {
			return nil, nil, errShape
		}
		at := -1
		for i, entry := range entries {
			if !used[i] && strings.HasPrefix(file.Name(), entry.Date+"_") && holds("one-"+format, content, []Entry{entry}) {
				at = i
				break
			}
		}
		if at < 0 {
			return nil, nil, lossy
		}
		used[at] = true
		contents, names = append(contents, content), append(names, file.Name())
	}
	return contents, names, nil
}
