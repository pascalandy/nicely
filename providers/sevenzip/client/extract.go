package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ExtractRequest describes an extraction. Flat drops the folders of the archive.
type ExtractRequest struct {
	Archive, Folder string
	Entries         []string
	Flat, DryRun    bool
}

// Extracted says what an extraction wrote, or would write in a dry run.
type Extracted struct {
	Counts Counts
	Format string
}

// Extract writes into a private folder first, and publishes only new files. It never replaces a file.
func (c *Client) Extract(req ExtractRequest) (Extracted, error) {
	// 7z replaces a star in the name of the output folder with the name of the archive.
	if req.Folder == "" || strings.Contains(req.Folder, "*") {
		return Extracted{}, usage("folder", req.Folder)
	}
	l, err := c.List(req.Archive)
	if err != nil {
		return Extracted{}, err
	}
	picked, err := l.selected(req.Entries)
	if err != nil {
		return Extracted{}, err
	}
	done := Extracted{Counts: Listing{Entries: picked}.Counts(), Format: l.Type}
	files := done.Counts.Files
	if req.Flat {
		done.Counts.Folders = 0
	}
	if files+done.Counts.Folders == 0 {
		return done, fail(CodeEmptyOutput, req.Archive)
	}
	info, err := os.Stat(req.Folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if !isFolder(parentOf(req.Folder)) {
			return done, usage("folder", req.Folder)
		}
	case err != nil:
		return done, outputError(req.Folder, err)
	case !info.IsDir():
		return done, fail(CodeOutputExists, req.Folder)
	default:
		for _, e := range picked {
			name := e.Path
			if req.Flat {
				name = path.Base(name)
			}
			target := req.Folder + "/" + name
			if _, err := os.Lstat(target); !e.Folder && e.Path != "" && filepath.IsLocal(name) && err == nil {
				return done, fail(CodeOutputExists, target)
			}
		}
	}
	if req.DryRun {
		return done, nil
	}
	err = inFolder(req.Folder, func(stage string) ([]string, error) {
		verb := "x"
		if req.Flat {
			verb = "e"
		}
		// -aou renames the second of two entries with one name, so no content is lost.
		args := append([]string{verb, "-spd", "-aou", noHash, "-o" + stage, "--", req.Archive}, req.Entries...)
		if _, err := c.must(req.Archive, args...); err != nil {
			return nil, err
		}
		names, wrote, err := staged(stage, req.Flat)
		if err != nil {
			return nil, err
		}
		if slices.Contains([]string{"7z", "zip", "tar", "wim"}, l.Type) && wrote != files || files > 0 && wrote == 0 {
			return nil, broken("number of extracted files")
		}
		return names, nil
	})
	return done, err
}

func parentOf(folder string) string {
	dir, _ := filepath.Split(strings.TrimRight(folder, "/"))
	if dir == "" {
		return "."
	}
	return dir
}

// staged lists the private folder, parents first, and refuses a link that leaves it.
// 7z refuses most of these links, and moves an absolute one below the private folder, where it would point nowhere later.
func staged(stage string, flat bool) (names []string, files int64, err error) {
	err = fs.WalkDir(os.DirFS(stage), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." {
			return err
		}
		switch d.Type() {
		case fs.ModeDir:
			if flat {
				return nil
			}
		case fs.ModeSymlink:
			to, err := os.Readlink(stage + "/" + rel)
			if err != nil {
				return err
			}
			// A ".." after a name could climb out through another link, so ".." is allowed only at the start.
			rest := to
			for strings.HasPrefix(rest, "../") {
				rest = rest[3:]
			}
			if rest != ".." && slices.Contains(strings.Split(rest, "/"), "..") || filepath.IsAbs(to) || !filepath.IsLocal(path.Join(path.Dir(rel), to)) {
				return fail(CodeUnsafeLink, rel)
			}
			files++
		case 0:
			files++
		default:
			return fail(CodeUnsafeLink, rel)
		}
		names = append(names, rel)
		return nil
	})
	var own *Error
	if err != nil && !errors.As(err, &own) {
		err = broken(err.Error())
	}
	return names, files, err
}

// Entry writes one file of an archive to a new file.
func (c *Client) Entry(archive, name string, t Target) (Written, error) {
	l, err := c.List(archive)
	if err != nil {
		return Written{}, err
	}
	var found []Entry
	for _, e := range l.Entries {
		if e.Path == name && !e.Folder {
			found = append(found, e)
		}
	}
	switch {
	case name == "" || len(found) == 0:
		return Written{}, fail(CodeEntryNotFound, name)
	case len(found) > 1:
		return Written{}, usage("ambiguous", name)
	case found[0].Size == 0:
		return Written{}, fail(CodeEmptyOutput, name)
	}
	out, overwrite, err := t.check(archive)
	w := Written{Output: t.Path, Overwrite: overwrite, Format: l.Type, Encrypted: found[0].Encrypted}
	if err != nil || t.DryRun {
		return w, err
	}
	w.Bytes, err = publish(out, func(stage string) error {
		f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return broken(err.Error())
		}
		r, err := c.run(f, "x", "-so", "-spd", noHash, "--", archive, name)
		info, statErr := f.Stat()
		if closeErr := f.Close(); statErr == nil {
			statErr = closeErr
		}
		switch {
		case err != nil:
			return err
		case r.exit == exitBreak:
			// The prompt goes to the stage with the content, so only the exit says that a password is missing.
			return fail(CodePasswordRequired, archive)
		case r.exit != 0:
			return mapFailure(archive, r)
		case statErr != nil || found[0].Size >= 0 && info.Size() != found[0].Size:
			return broken("size of the extracted entry")
		}
		return nil
	})
	return w, err
}

// SplitRequest describes an archive in volumes, which 7z names <Path>.001, <Path>.002, and so on.
type SplitRequest struct {
	CreateRequest
	VolumeSize string
}

var (
	volumeSize = regexp.MustCompile(`^[1-9][0-9]{0,11}[bkmg]?$`)
	volumeName = regexp.MustCompile(`^\.[0-9]{3,}$`)
)

// Split writes a 7z archive in volumes. It never replaces a volume, because an old one could stay behind the new set.
func (c *Client) Split(req SplitRequest) (Written, []string, error) {
	dir, name := filepath.Split(req.Path)
	if name == "" || filepath.Ext(name) != ".7z" {
		return Written{}, nil, usage("split_name", req.Path)
	}
	if !volumeSize.MatchString(req.VolumeSize) {
		return Written{}, nil, usage("volume_size", req.VolumeSize)
	}
	if err := c.prepare(&req.CreateRequest); err != nil {
		return Written{}, nil, err
	}
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Written{}, nil, outputError(req.Path, err)
	}
	for _, e := range entries {
		if end, ok := strings.CutPrefix(e.Name(), name); ok && volumeName.MatchString(end) {
			return Written{}, nil, fail(CodeOutputExists, filepath.Join(dir, e.Name()))
		}
	}
	w := Written{Output: req.Path, Format: req.Format}
	if req.DryRun {
		return w, nil, nil
	}
	var volumes []string
	err = inFolder(dir, func(stage string) ([]string, error) {
		first := stage + "/" + name
		args := append(c.createArgs(req.CreateRequest), "-v"+req.VolumeSize, "-xr!"+filepath.Base(stage), first, "--")
		r, err := c.must(req.Path, append(args, req.Inputs...)...)
		if err != nil {
			return nil, err
		}
		names, _, err := staged(stage, false)
		if err != nil {
			return nil, err
		}
		for i, volume := range names {
			info, err := os.Stat(stage + "/" + volume)
			if err != nil || volume != fmt.Sprintf("%s.%03d", name, i+1) {
				return nil, broken("names of the volumes")
			}
			w.Bytes += info.Size()
			volumes = append(volumes, filepath.Join(dir, volume))
		}
		if len(volumes) == 0 {
			return nil, broken("names of the volumes")
		}
		w.Counts, w.Encrypted, err = c.compare(first+".001", r, req.CreateRequest)
		return names, err
	})
	return w, volumes, err
}
