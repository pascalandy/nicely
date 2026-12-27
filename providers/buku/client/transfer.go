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
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// folderTag is the tag that buku gives each bookmark when it reads its own HTML export.
const folderTag = "buku bookmarks"

// formats holds how each written format marks one bookmark and ends. JSON is only read.
var formats = map[string]struct{ mark, end string }{
	"html": {"<DT><A HREF=", "</DL><p>"}, "xbel": {"<bookmark href=", "</xbel>"}, "rss": {"<link href=", "</feed>"},
	"atom": {"<link href=", "</feed>"}, "md": {"- ", ""}, "org": {"* [[", ""}, "db": {}, "json": {},
}

// format takes the format of a file from its flag or from its name.
func format(given, path string) (string, error) {
	if given == "" {
		given = strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	}
	if given == "htm" {
		given = "html"
	}
	if _, known := formats[given]; !known {
		return "", &InvalidError{Hint: "format", Detail: path}
	}
	return given, nil
}

// contents reads what one file holds, through an empty private database.
func (c Client) contents(ctx context.Context, dir, file, subject string) ([]Bookmark, error) {
	empty := filepath.Join(dir, "contents.db")
	var decided *WrapError
	if _, _, err := c.run(ctx, empty, subject, duplicate, "--import="+file); errors.As(err, &decided) {
		return nil, err
	} else if err != nil {
		return nil, &CodeError{Code: CodeInputInvalid, Detail: subject}
	}
	return c.list(ctx, empty, subject)
}

// Import reads bookmarks from a file. A known address keeps its title and note, and gets the new tags.
// It also gives the format and the number of bookmarks that buku found in the file.
func (c Client) Import(ctx context.Context, call provider.Call, w Write, input, given string) (Change, string, int, error) {
	kind, err := format(given, input)
	if given == "chromium" {
		kind, err = given, nil
	}
	if err != nil {
		return Change{}, "", 0, err
	}
	err = platform.CheckRegularInput(input)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Change{}, "", 0, &CodeError{Code: CodeFileNotFound, Detail: input}
	case errors.Is(err, fs.ErrPermission):
		return Change{}, "", 0, &CodeError{Code: CodePermissionDenied, Detail: input}
	case err != nil:
		return Change{}, "", 0, &InvalidError{Hint: "input", Detail: input}
	}
	if info, err := os.Stat(input); err != nil || info.Size() > fileLimit {
		return Change{}, "", 0, &InvalidError{Hint: "input", Detail: input}
	}
	if path, err := locate(w.Database); err == nil && errors.Is(platform.CheckDistinctPaths(input, path), platform.ErrSamePath) {
		return Change{}, "", 0, &InvalidError{Hint: "input", Detail: input}
	}
	count := 0
	result, err := c.change(ctx, call, w, true, func(c Client, dir string, before []Bookmark) (step, error) {
		if kind == "chromium" {
			return c.browser(ctx, dir, input, before, &count)
		}
		file := filepath.Join(dir, "input."+kind)
		if err := copyParts(input, file); err != nil {
			return step{}, err
		}
		if cut, err := cutFile(kind, file); err != nil || cut {
			return step{}, errors.Join(err, &CodeError{Code: CodeInputInvalid, Detail: input})
		}
		found, err := c.contents(ctx, dir, file, input)
		if err != nil {
			return step{}, err
		}
		if count = len(found); count == 0 {
			return step{}, &CodeError{Code: CodeNoBookmarks, Detail: input}
		}
		return step{[]string{"--import=" + file}, merge(before, found, kind != "db")}, nil
	})
	return result, kind, count, err
}

// merge adds the new records. A known one gets the new tags, except from a database.
func merge(before, found []Bookmark, tags bool) []Bookmark {
	want, at := slices.Clone(before), map[string]int{}
	for i, b := range want {
		at[b.URL] = i
	}
	for _, b := range found {
		i, known := at[b.URL]
		switch {
		case !known:
			want = append(want, b)
		case tags:
			want[i].Tags = slices.Concat(want[i].Tags, b.Tags)
		}
	}
	return want
}

// Exported is a planned or written export.
type Exported struct {
	Database, Format string
	Count            int
	// Altered counts the bookmarks that buku does not read back the same, and LostNotes those whose note is not in the file.
	Altered, LostNotes int
	Overwrite          bool
	Bytes              int64
}

// Export writes every bookmark to one file.
func (c Client) Export(ctx context.Context, call provider.Call, w Write, output, given string) (Exported, error) {
	kind, err := format(given, output)
	if err != nil || kind == "json" {
		return Exported{}, &InvalidError{Hint: "format", Detail: output}
	}
	c, err = c.checked(ctx, call)
	if err != nil {
		return Exported{}, err
	}
	d, err := open(w.Database, false, false)
	if err != nil {
		return Exported{}, err
	}
	for _, part := range parts {
		if err := platform.CheckDistinctPaths(d.path+part, output); errors.Is(err, platform.ErrSamePath) || err != nil && part == "" {
			return Exported{}, &InvalidError{Hint: "output", Detail: output}
		}
	}
	_, missing := os.Lstat(output)
	out := platform.FileOutput{Path: output, Replace: w.Force}
	if err := out.Check(); err != nil {
		return Exported{}, outputError(output, err)
	}
	result := Exported{Database: d.path, Format: kind, Overwrite: missing == nil}
	err = private(func(dir string) error {
		if w.Dry {
			_, err := c.staged(ctx, d, dir, &result)
			return err
		}
		var content []byte
		var err, failed error
		// buku runs inside Publish, which then sees every change of the output since its start.
		result.Bytes, err = out.Publish(
			func(stage string) error {
				if content, failed = c.staged(ctx, d, dir, &result); failed != nil {
					return failed
				}
				return os.WriteFile(stage, content, 0o600)
			},
			func(r io.Reader) error {
				got, err := io.ReadAll(r)
				if err == nil && !bytes.Equal(got, content) {
					err = errShape
				}
				return err
			},
		)
		if failed != nil {
			return failed // It names the database, not the output.
		}
		if err != nil {
			return outputError(output, err)
		}
		return nil
	})
	return result, err
}

// staged writes the export in the private folder and reads it back with buku.
func (c Client) staged(ctx context.Context, d database, dir string, result *Exported) ([]byte, error) {
	copied, file := filepath.Join(dir, "work.db"), filepath.Join(dir, "export."+result.Format)
	if err := d.copyTo(copied); err != nil {
		return nil, err
	}
	all, err := c.list(ctx, copied, d.path)
	if err != nil {
		return nil, err
	}
	if result.Count = len(all); result.Count == 0 {
		return nil, &CodeError{Code: CodeNoBookmarks, Detail: d.path}
	}
	said, _, err := c.run(ctx, copied, d.path, "", "--export="+file)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	form := formats[result.Format]
	if strings.TrimSpace(said) != strconv.Itoa(result.Count)+" exported" ||
		strings.Count(string(content), form.mark) < result.Count || !strings.HasSuffix(strings.TrimSpace(string(content)), form.end) {
		return nil, errShape
	}
	back, err := c.contents(ctx, dir, file, result.Format)
	var refused *CodeError
	if errors.As(err, &refused) && refused.Code == CodeInputInvalid {
		return nil, &CodeError{Code: CodeFormatUnfit, Detail: result.Format}
	}
	if err != nil {
		return nil, err
	}
	have, whole := byURL(back), result.Format == "db"
	for _, b := range all {
		got := have[b.URL]
		if !whole {
			// buku writes a note to HTML, XBEL, and RSS, but reads it back in another form or not at all.
			got.Note = b.Note
			got.Tags, b.Tags = without(got.Tags, folderTag), without(b.Tags, folderTag)
		}
		if !got.same(b) {
			result.Altered++
		}
		if b.Note != "" && (result.Format == "md" || result.Format == "org") {
			result.LostNotes++
		}
	}
	if whole && result.Altered > 0 {
		return nil, errShape
	}
	return content, nil
}

func without(tags []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(tags), func(tag string) bool { return tag == name })
}
