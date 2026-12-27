package client

import (
	"context"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is one line of a listing.
type Entry struct {
	Archive string `json:"archive"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Target  string `json:"target,omitempty"`
}

// Listing holds the members of the archives, in their order.
type Listing struct {
	Entries []Entry
	Formats []string
	Totals
}

// Drawing is an archive drawn as a tree.
type Drawing struct {
	Text, Format string
	Lines, Depth int
}

// peel decodes each outer stream of a file on its own, so that its end is checked. It gives the innermost file.
// Errors name the input.
func (c Client) peel(ctx context.Context, call provider.Call, input, first string, f format, r Reading, work string) (string, error) {
	file := first
	for i := len(f.streams) - 1; i >= 0; i-- {
		if err := checkMarks(input, file, f.streams[i]); err != nil {
			return "", err
		}
		dir := work + "/stream" + itoa(i)
		if _, err := c.run(ctx, call, input, r, "--quiet", "--yes", "decompress", "--format", f.streams[i], "--dir", platform.FileArg(dir), "--", platform.FileArg(file)); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || !entries[0].Type().IsRegular() {
			return "", errShape(input, "ouch wrote no single file")
		}
		if file != first {
			if err := os.Remove(file); err != nil {
				return "", err
			}
		}
		file = dir + "/" + entries[0].Name()
	}
	if f.archive == "" {
		return file, nil
	}
	return file, checkMarks(input, file, f.archive)
}

func checkMarks(input, file, kind string) error {
	whole, err := marks(file, kind)
	if err == nil && !whole {
		err = fail(CodeInvalidArchive, "invalid_archive", input)
	}
	return err
}

// names lists the members. The quiet listing has no header and no link target.
func (c Client) names(ctx context.Context, call provider.Call, input, file, kind string, r Reading) ([]string, error) {
	text, err := c.run(ctx, call, input, r, "--quiet", "--yes", "list", "--format", kind, "--", platform.FileArg(file))
	return lines(text), err
}

func lines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// unpack extracts a whole archive into a private folder and checks what ouch wrote. Errors name the input.
func (c Client) unpack(ctx context.Context, call provider.Call, input, first, stem string, f format, r Reading, work string) (tree, error) {
	file, err := c.peel(ctx, call, input, first, f, r, work)
	if err != nil {
		return tree{}, err
	}
	out := work + "/out"
	if f.archive == "" {
		if err := os.Mkdir(out, 0o700); err != nil {
			return tree{}, err
		}
		// stagedreplace: The extracted file gets a private name before the archive is inspected.
		if err := os.Rename(file, out+"/"+stem); err != nil {
			return tree{}, err
		}
		return scan(out)
	}
	listed, err := c.names(ctx, call, input, file, f.archive, r)
	if err != nil {
		return tree{}, err
	}
	if _, err := c.run(ctx, call, input, r, "--quiet", "--yes", "decompress", "--format", f.archive, "--dir", platform.FileArg(out), "--", platform.FileArg(file)); err != nil {
		return tree{}, err
	}
	t, err := scan(out)
	if err != nil {
		return t, err
	}
	// ouch does not apply its bound to rar.
	if r.MaxBytes > 0 && t.Bytes > r.MaxBytes {
		return t, fail(CodeTooLarge, "too_large", input)
	}
	if err := t.complete(input, listed); err != nil {
		return t, err
	}
	// ouch checks the content, and not the size that the zip declares. A zip that only ouch can read has no second opinion.
	if f.archive == "zip" {
		if size, err := zipBytes(file); err == nil && size != uint64(t.Bytes) {
			return t, fail(CodeInvalidArchive, "invalid_archive", input)
		}
	}
	return t, nil
}

// read peels one archive in a temporary folder and gives its innermost file to use.
func (c Client) read(ctx context.Context, call provider.Call, path string, r Reading, use func(file string, f format) error) error {
	_, f, err := r.archive(path)
	if err != nil {
		return err
	}
	if f.archive == "" {
		return fail(CodeNotListable, "not_listable", path)
	}
	work, err := workFolder(os.TempDir())
	if err != nil {
		return err
	}
	defer removeTree(work)
	file, err := c.peel(ctx, call, path, path, f, r, work)
	if err != nil {
		return err
	}
	return use(file, f)
}

// List reads the members of each archive.
func (c Client) List(ctx context.Context, call provider.Call, paths []string, r Reading) (Listing, error) {
	res := Listing{Entries: []Entry{}}
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	if err := r.prepare(); err != nil {
		return res, err
	}
	for _, path := range paths {
		err := c.read(ctx, call, path, r, func(file string, f format) error {
			names, err := c.names(ctx, call, path, file, f.archive, r)
			if err != nil {
				return err
			}
			text, err := c.run(ctx, call, path, r, "--yes", "list", "--format", f.archive, "--", platform.FileArg(file))
			if err != nil {
				return err
			}
			res.Formats = append(res.Formats, f.String())
			return res.merge(path, names, lines(text))
		})
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// merge joins the two listings of ouch. Only the full one shows a link, and only the quiet one ends each name.
func (l *Listing) merge(archive string, names, full []string) error {
	if len(full) != len(names)+1 || !strings.HasPrefix(full[0], "Archive: ") {
		return errShape(archive, "unexpected listing")
	}
	for i, name := range names {
		rest, ok := strings.CutPrefix(full[i+1], name)
		if !ok || name == "" {
			return errShape(archive, "unexpected listing line")
		}
		e := Entry{Archive: archive, Name: name, Kind: KindFile}
		target, linked := strings.CutPrefix(rest, " -> ")
		switch {
		case linked:
			e.Kind, e.Target = KindLink, target
			if old, hard := strings.CutSuffix(target, " (hardlink)"); hard {
				e.Kind, e.Target = KindHardlink, old
			}
		case rest != "":
			return errShape(archive, "unexpected listing line")
		case strings.HasSuffix(name, "/"):
			e.Kind = KindFolder
		}
		switch e.Kind {
		case KindFolder:
			l.Folders++
		case KindLink:
			l.Links++
		default:
			l.Files++
		}
		l.Entries = append(l.Entries, e)
	}
	return nil
}

var branch = regexp.MustCompile(`^((?:│  |   )*)[├└]── .`)

// Draw gives the tree that ouch draws.
func (c Client) Draw(ctx context.Context, call provider.Call, path string, r Reading) (Drawing, error) {
	var res Drawing
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	if err := r.prepare(); err != nil {
		return res, err
	}
	err := c.read(ctx, call, path, r, func(file string, f format) (err error) {
		res.Format = f.String()
		res.Text, err = c.run(ctx, call, path, r, "--quiet", "--yes", "list", "--tree", "--format", f.archive, "--", platform.FileArg(file))
		if err != nil {
			return err
		}
		for _, line := range lines(res.Text) {
			at := branch.FindStringSubmatch(line)
			if at == nil {
				return errShape(path, "unexpected tree line")
			}
			res.Lines++
			res.Depth = max(res.Depth, len([]rune(at[1]))/3+1)
		}
		return nil
	})
	return res, err
}
