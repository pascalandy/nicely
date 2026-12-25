package client

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ChangeRequest describes one change of an archive. An empty Path of Target replaces the archive itself.
type ChangeRequest struct {
	Target
	Archive string
	// Delete names entries to take out.
	Delete []string
	// From and To rename one entry, or one folder with its content.
	From, To string
	// Inputs names files to add. Sync takes out what is gone from the disk. ReplaceOlder also replaces a newer entry.
	Inputs             []string
	Sync, ReplaceOlder bool
}

// Changed says what a change did. Before and After count the entries.
type Changed struct {
	Written
	Before, After int
	Added         Counts
}

// Change edits a private copy, checks the copy, then publishes it. The archive keeps its bytes until then.
func (c *Client) Change(req ChangeRequest) (Changed, error) {
	if req.Path == "" {
		req.Path = req.Archive
	}
	was := look(req.Path)
	before, err := c.List(req.Archive)
	if err != nil {
		return Changed{}, err
	}
	if before.Split || before.Volumes > 1 || before.Prefixed || !slices.Contains([]string{"7z", "zip", "tar", "wim"}, before.Type) {
		return Changed{}, fail(CodeUnsupportedChange, req.Archive)
	}
	// Without the password, 7z would add files in the clear beside the encrypted ones.
	if before.Encrypted() && c.password == "" {
		return Changed{}, fail(CodePasswordRequired, req.Archive)
	}
	if c.password != "" && len(req.Inputs) > 0 {
		if before.Type != "7z" && before.Type != "zip" {
			return Changed{}, usage("encrypt", req.Archive)
		}
		if before.clear() {
			return Changed{}, usage("clear_files", req.Archive)
		}
		if before.Type == "zip" && !c.zipPassword() {
			return Changed{}, usage("zip_password", "--password-file")
		}
	}
	args, want, gone, err := req.plan(before)
	if err != nil {
		return Changed{}, err
	}
	protected := slices.Clone(req.Inputs)
	if req.Path != req.Archive {
		protected = append(protected, req.Archive)
	}
	out, overwrite, err := req.check(was, protected...)
	done := Changed{Written: Written{Output: req.Path, Overwrite: overwrite, Format: before.Type}, Before: len(before.Entries), After: len(want)}
	if err != nil || req.DryRun {
		return done, err
	}
	done.Bytes, err = publish(out, func(stage string) error {
		if err := copyFile(req.Archive, stage); err != nil {
			return err
		}
		words := []string{args[0], "-sae", "-spd", without(stage)}
		if c.password != "" && args[0] == "u" {
			words = append(words, "-p")
		}
		at := slices.Index(args, "--")
		words = append(append(append(words, args[1:at]...), stage), args[at:]...)
		r, err := c.run(nil, words...)
		if err != nil {
			return err
		}
		// With --sync, 7z warns once per input that is gone from the disk, and exits 1.
		warned := warning.FindAllStringSubmatch(r.stderr, -1)
		expected := r.exit == 1 && gone > 0 && len(warned) == gone && !slices.ContainsFunc(warned, func(m []string) bool { return m[1] != "2" })
		if r.exit != 0 && !expected {
			return mapFailure(req.Archive, r)
		}
		if done.Added, err = added(r.stdout); err != nil {
			return err
		}
		if done.Counts, err = c.Test(stage); err != nil {
			var own *Error
			if errors.As(err, &own) {
				own.Path = req.Archive
			}
			return err
		}
		after, err := c.list(stage)
		if err != nil {
			return err
		}
		done.After, done.Encrypted = len(after.Entries), after.Encrypted()
		return req.verify(before, after, want)
	})
	return done, err
}

// plan returns the call of 7z, the paths that a delete or a rename leaves, and the number of inputs that are gone.
// 7z exits 0 when a name matches no entry, so the listing refuses that name here.
func (req ChangeRequest) plan(before Listing) (args, want []string, gone int, err error) {
	switch {
	case slices.ContainsFunc(append([]string{req.From}, req.Delete...), func(name string) bool { return strings.HasPrefix(name, "./") }):
		// 7z exits 0 and changes nothing for such a name, which tar gives to the files of the current folder.
		return nil, nil, 0, fail(CodeUnsupportedChange, req.Archive)
	case len(req.Delete) > 0:
		picked, err := before.selected(req.Delete)
		if err != nil {
			return nil, nil, 0, err
		}
		want = slices.DeleteFunc(before.paths(), func(path string) bool {
			return slices.ContainsFunc(picked, func(e Entry) bool { return e.Path == path })
		})
		return append([]string{"d", "--"}, req.Delete...), want, 0, nil
	case req.From != "":
		if !filepath.IsLocal(req.To) || filepath.Clean(req.To) != req.To || req.To == "." {
			return nil, nil, 0, usage("entry_name", req.To)
		}
		if !before.holds(req.From) {
			return nil, nil, 0, fail(CodeEntryNotFound, req.From)
		}
		if before.holds(req.To) {
			return nil, nil, 0, fail(CodeEntryExists, req.To)
		}
		// An entry below a file would make an archive that no program can extract.
		for _, e := range before.Entries {
			if !e.Folder && e.Path != req.To && under(req.To, e.Path) && !under(e.Path, req.From) {
				return nil, nil, 0, fail(CodeEntryExists, e.Path)
			}
		}
		want = before.paths()
		for i, path := range want {
			if under(path, req.From) {
				want[i] = req.To + strings.TrimPrefix(path, req.From)
			}
		}
		// A wim gets an entry for each new folder above the new name. The other formats get none.
		for dir := filepath.Dir(req.To); before.Type == "wim" && dir != "."; dir = filepath.Dir(dir) {
			if !slices.Contains(want, dir) {
				want = append(want, dir)
			}
		}
		slices.Sort(want)
		return []string{"rn", "--", req.From, req.To}, want, 0, nil
	}
	for _, input := range req.Inputs {
		if _, err := os.Lstat(input); req.Sync && os.IsNotExist(err) && before.holds(stored(input)) {
			gone++
			continue
		}
		if err := checkInput(input, true); err != nil {
			return nil, nil, 0, err
		}
	}
	return append([]string{"u", req.rules(), "--"}, operands(req.Inputs)...), before.paths(), gone, nil
}

// rules gives one action per state of a file, as -u of 7z defines them.
// The state q is a file that is gone from the disk. The state x is a file that is older on the disk.
func (req ChangeRequest) rules() string {
	q, x := "1", "1"
	if req.Sync {
		q = "0"
	}
	if req.ReplaceOlder {
		x = "2"
	}
	return "-up1q" + q + "r2x" + x + "y2z1w2"
}

// stored returns the name that 7z gives to an input. It keeps only the last word of an absolute path or of a path with "..".
// It is "." when 7z stores the content of a folder without the folder.
func stored(input string) string {
	if input == "." || strings.HasSuffix(input, "/.") {
		return "."
	}
	if filepath.IsAbs(input) || slices.Contains(strings.Split(input, "/"), "..") {
		return filepath.Base(input)
	}
	return filepath.Clean(input)
}

func (req ChangeRequest) verify(before, after Listing, want []string) error {
	if len(req.Inputs) == 0 {
		if !slices.Equal(after.paths(), want) {
			return broken("entries after the change")
		}
		return nil
	}
	for _, input := range req.Inputs {
		name := stored(input)
		if _, err := os.Lstat(input); err == nil && name != "." && name != ".." && !after.holds(name) {
			return broken("entries after the update")
		}
	}
	if req.Sync {
		return nil
	}
	for _, e := range before.Entries {
		if e.Path != "" && !after.holds(e.Path) {
			return broken("entries after the update")
		}
	}
	return nil
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return fail(CodePermissionDenied, from)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return broken(err.Error())
	}
	_, err = io.Copy(dst, src)
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return broken(err.Error())
	}
	return nil
}
