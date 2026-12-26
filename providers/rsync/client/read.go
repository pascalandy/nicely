package client

import (
	"context"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/provider"
)

// ItemLimit bounds the rows of one answer. The counts always cover every row.
const ItemLimit = 1000

// Listing counts the content of one file or folder.
type Listing struct {
	Files, Folders, Links, Others int
	Bytes                         int64
	Entries                       []Entry
}

// List reads the metadata of a file, or of a folder and all that it holds.
func (c Client) List(ctx context.Context, call provider.Call, path string, exclude []string) (Listing, error) {
	if err := c.check(ctx, call); err != nil {
		return Listing{}, err
	}
	info, err := kindOf(path)
	if err != nil {
		return Listing{}, err
	}
	args, err := excludes(exclude)
	if err != nil {
		return Listing{}, err
	}
	args = append(args, "--list-only", "--no-human-readable")
	if info.IsDir() {
		args = append(args, "--recursive", "--", folderArg(path))
	} else {
		args = append(args, "--copy-links", "--", localArg(path))
	}
	ended, err := c.exec(ctx, call, path, args...)
	if err != nil {
		return Listing{}, err
	}
	if ended.Exit != 0 {
		return Listing{}, mapFailure(path, ended)
	}
	entries, err := parseList(ended.Stdout)
	if err != nil {
		return Listing{}, err
	}
	result := Listing{Entries: entries}
	for _, e := range entries {
		switch e.Type {
		case "file":
			result.Files++
			result.Bytes += e.Size
		case "folder":
			result.Folders++
		case "link":
			result.Links++
		default:
			result.Others++
		}
	}
	return result, nil
}

// Change is one difference that Compare found.
type Change struct {
	Path   string `json:"path"`
	Change string `json:"change"`
}

// Comparison counts what the destination lacks, holds with other content, or holds in addition.
type Comparison struct {
	Missing, Changed, Extraneous, Skipped int
	Changes                               []Change
}

// Compare reads the content of both sides. The option --dry-run keeps each side unchanged.
func (c Client) Compare(ctx context.Context, call provider.Call, source, destination string, exclude []string) (Comparison, error) {
	if err := c.check(ctx, call); err != nil {
		return Comparison{}, err
	}
	from, err := kindOf(source)
	if err != nil {
		return Comparison{}, err
	}
	to, err := kindOf(destination)
	if err != nil {
		return Comparison{}, err
	}
	if from.IsDir() != to.IsDir() {
		return Comparison{}, usage("compare", "one side is a file and the other is a folder")
	}
	args, err := excludes(exclude)
	if err != nil {
		return Comparison{}, err
	}
	// The second --itemize-changes also reports each unchanged file, so the client can check its access.
	args = append(args, "--dry-run", "--itemize-changes", "--itemize-changes", "--checksum", itemFormat)
	if from.IsDir() {
		args = append(args, "--recursive", "--links", "--delete", "--", folderArg(source), folderArg(destination))
	} else {
		real, err := resolved(destination)
		if err != nil {
			return Comparison{}, err
		}
		args = append(args, "--copy-links", "--", localArg(source), localArg(real))
	}
	ended, err := c.exec(ctx, call, source, args...)
	if err != nil {
		return Comparison{}, err
	}
	if ended.Exit != 0 {
		return Comparison{}, mapFailure(source, ended)
	}
	items, skipped, err := parseItems(ended.Stdout)
	if err != nil {
		return Comparison{}, err
	}
	result := Comparison{Skipped: skipped, Changes: []Change{}}
	for _, i := range items {
		change := "changed"
		switch {
		case i.deleted():
			change = "extraneous"
			result.Extraneous++
		case i.created():
			change = "missing"
			result.Missing++
		default:
			if err := readable(from.IsDir(), i, source, destination); err != nil {
				return Comparison{}, err
			}
			if i.unchanged() {
				continue
			}
			result.Changed++
		}
		result.Changes = append(result.Changes, Change{Path: strings.ToValidUTF8(i.name, "\uFFFD"), Change: change})
	}
	return result, nil
}

// readable refuses a file that rsync could not read. With --checksum, rsync exits 0 there. It reports a change that it
// never saw, or no change when it can read neither side. It compares a link by its text, so the target does not matter.
func readable(folder bool, i item, sides ...string) error {
	if i.code[1] != 'f' {
		return nil
	}
	for _, path := range sides {
		if folder {
			path += "/" + i.name
		}
		if unix.Access(path, unix.R_OK) == unix.EACCES {
			return coded(CodePermissionDenied, path)
		}
	}
	return nil
}
