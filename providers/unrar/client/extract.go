package client

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The values of --existing.
const (
	ExistingSkip    = "skip"
	ExistingUpdate  = "update"
	ExistingFreshen = "freshen"
)

// ExtractRequest describes an extraction. An empty filter selects everything.
type ExtractRequest struct {
	Archive, Folder  string
	Entries, Exclude []string
	// SmallerThan and LargerThan are sizes in bytes. A negative one is unset.
	SmallerThan, LargerThan int64
	// After and Before are local times.
	After, Before string
	// Flat drops the folders. Strip takes this path off the start of each name.
	Flat                 bool
	Strip                string
	Lowercase, Uppercase bool
	SkipLinks, Versions  bool
	// KeepBroken also saves a file whose checksum is wrong.
	KeepBroken bool
	// Existing says what to do with files that exist. Force replaces them all.
	Existing      string
	Force, DryRun bool
}

// Extracted says what an extraction wrote, or would write in a dry run.
type Extracted struct {
	Files, Folders, Links     int
	Bytes                     int64
	Format                    string
	Creates                   bool
	Replaced, Skipped, Broken int
}

// Extract writes into a private folder first, checks the files, then publishes them.
// A dry run does the same in the temporary folder, and publishes nothing.
func (c *Client) Extract(req ExtractRequest) (Extracted, error) {
	if err := req.check(); err != nil {
		return Extracted{}, err
	}
	l, switches, err := c.plan(&req)
	if err != nil {
		return Extracted{}, err
	}
	done := Extracted{Format: l.Format}
	_, err = os.Stat(req.Folder)
	done.Creates = err != nil
	protected := append([]string{req.Archive, c.secret}, l.Volumes...)
	produce := func(stage string) (content, error) {
		got, err := c.unpack(req, l, switches, stage, &done)
		if err != nil {
			return got, err
		}
		done.Files, done.Folders, done.Links, done.Bytes = got.files, got.dirs, got.links, got.bytes
		err = got.occupied(req, protected, c.before)
		done.Replaced = len(got.was)
		return got, err
	}
	if !req.DryRun {
		return done, inFolder(req.Folder, produce)
	}
	stage, err := os.MkdirTemp("", ".ncly-unrar-")
	if err != nil {
		return done, broken(err.Error())
	}
	defer discard(stage)
	_, err = produce(stage)
	return done, err
}

// unpack runs unrar on the private folder. An empty file with the time of the existing one stands for
// each file that exists, so that unrar itself decides which ones to replace.
func (c *Client) unpack(req ExtractRequest, l Listing, switches []string, stage string, done *Extracted) (content, error) {
	if err := req.clear(l); err != nil {
		return content{}, err
	}
	seeds, before, expected := map[string]time.Time{}, map[string]fs.FileInfo{}, 0
	for _, e := range l.Entries {
		if e.Kind == KindFolder {
			continue
		}
		name := req.rename(e.Path)
		info, err := os.Lstat(req.Folder + "/" + name)
		before[name] = info
		if err != nil && req.Existing == ExistingFreshen {
			continue
		}
		expected++
		if err != nil || req.Existing == "" {
			continue
		}
		seed := stage + "/" + name
		if err := errors.Join(os.MkdirAll(path.Dir(seed), 0o700), os.WriteFile(seed, nil, 0o600), os.Chtimes(seed, info.ModTime(), info.ModTime())); err != nil {
			return content{}, broken(err.Error())
		}
		seeds[name] = info.ModTime()
	}
	verb := "x"
	if req.Flat {
		verb = "e"
	}
	switches = append([]string{"-idq"}, switches...)
	switches = append(switches, map[string][]string{
		"": {"-or"}, ExistingSkip: {"-o-"}, ExistingUpdate: {"-o+", "-u"}, ExistingFreshen: {"-o+", "-f"},
	}[req.Existing]...)
	for name, on := range map[string]bool{"-ol-": req.SkipLinks, "-ver": req.Versions, "-kb": req.KeepBroken, "-ap" + req.Strip: req.Strip != ""} {
		if on {
			switches = append(switches, name)
		}
	}
	r, err := c.run(nil, verb, switches, req.Archive, append(slices.Clone(req.Entries), stage+"/")...)
	if err != nil {
		return content{}, err
	}
	nothing := r.exit == 10 && req.Existing != "" // unrar replaced no file.
	if r.exit != 0 && !nothing {
		err := c.mapFailure(req.Archive, r)
		var own *Error
		if !req.KeepBroken || !errors.As(err, &own) || own.Code != CodeInvalidArchive {
			return content{}, err
		}
		done.Broken = len(checksumError.FindAllString(r.stderr, -1))
	}
	got, err := scan(stage, seeds)
	got.before = before
	if err != nil {
		return got, err
	}
	done.Skipped = len(seeds) - got.changed
	// unrar exits 0 when it leaves out a file, or writes fewer bytes than the archive declares.
	if req.KeepBroken {
		return got, nil
	}
	if got.files+got.links+done.Skipped != expected || req.Existing == "" && !slices.ContainsFunc(l.Entries, linked) && got.bytes != l.Counts().Bytes {
		return got, fail(CodeInvalidArchive, req.Archive)
	}
	return got, nil
}

// clear refuses a folder that holds something of another type at the place of an entry, before any work.
// A link at the place of a folder could lead out of the output folder.
func (r *ExtractRequest) clear(l Listing) error {
	seen := map[string]bool{}
	for _, e := range l.Entries {
		if e.Kind == KindFolder && (r.Flat || e.Path == r.Strip) {
			continue
		}
		name := path.Clean(r.rename(e.Path))
		for up := name; up != "." && !seen[up]; up = path.Dir(up) {
			folder := up != name || e.Kind == KindFolder
			seen[up] = folder
			target := strings.TrimSuffix(r.Folder, "/") + "/" + up
			info, err := os.Lstat(target)
			if err == nil && (folder && !info.IsDir() || !folder && info.Mode().Type()&^fs.ModeSymlink != 0) {
				return fail(CodeOutputExists, target)
			}
		}
	}
	return nil
}

func linked(e Entry) bool { return e.Kind != KindFile && e.Kind != KindFolder }

// occupied finds the files that the new ones replace, before any of them moves.
func (got *content) occupied(req ExtractRequest, protected []string, before *platform.OutputListing) error {
	got.was = map[string]fs.FileInfo{}
	for _, name := range got.names {
		target := strings.TrimSuffix(req.Folder, "/") + "/" + name
		info, err := os.Lstat(target)
		_, folder := got.folders[name]
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return outputError(target, err)
		case folder:
			// A link could lead out of the output folder.
			if !info.IsDir() {
				return fail(CodeOutputExists, target)
			}
			continue
		case info.Mode().Type()&^fs.ModeSymlink != 0:
			return fail(CodeOutputExists, target)
		}
		for _, path := range protected {
			if other, err := os.Stat(path); path != "" && err == nil && os.SameFile(info, other) {
				return usage("same_file", target)
			}
		}
		if !req.Force && req.Existing == "" {
			return fail(contract.ConfirmationRequired, target)
		}
		// A file that another program wrote during the work is not the one that the caller allows to replace.
		if old, planned := got.before[name]; planned && (old == nil || !platform.Unchanged(old, info)) {
			return fail(CodeOutputConflict, target)
		}
		if old := before.Find(name); before != nil && (old == nil || !platform.Unchanged(old, info)) {
			return fail(CodeOutputConflict, target)
		}
		got.was[name] = info
	}
	return nil
}
