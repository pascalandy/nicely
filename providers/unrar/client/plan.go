package client

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// moment reads a date, or a date with a time.
func moment(raw string) (string, error) {
	for _, layout := range []string{time.DateOnly, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Format("20060102150405"), nil
		}
	}
	return "", usage("time", raw)
}

// filters gives the switches that lt and x read in the same way.
func (r *ExtractRequest) filters() ([]string, error) {
	var out []string
	// unrar changes the case first. It compares each mask, and the path of -ap, with the new names.
	if r.Lowercase || r.Uppercase {
		change, set := strings.ToLower, "-cl"
		if r.Uppercase {
			change, set = strings.ToUpper, "-cu"
		}
		for _, name := range slices.Concat(r.Entries, r.Exclude, []string{r.Strip}) {
			if change(name) != name {
				return nil, usage("new_case", name)
			}
		}
		out = append(out, set)
	}
	for i, name := range r.Entries {
		// An operand that ends with a slash is the output folder for unrar.
		if r.Entries[i] = strings.TrimRight(name, "/"); r.Entries[i] == "" {
			return nil, usage("entry", name)
		}
	}
	for _, name := range r.Exclude {
		if name = strings.TrimRight(name, "/"); name == "" || name[0] == '@' {
			return nil, usage("exclude", name) // -x@ reads a list file.
		}
		out = append(out, "-x"+name)
	}
	if r.SmallerThan >= 0 {
		out = append(out, "-sl"+strconv.FormatInt(r.SmallerThan, 10))
	}
	if r.LargerThan >= 0 {
		out = append(out, "-sm"+strconv.FormatInt(r.LargerThan, 10))
	}
	for _, f := range []struct{ name, raw string }{{"-ta", r.After}, {"-tb", r.Before}} {
		if f.raw == "" {
			continue
		}
		t, err := moment(f.raw)
		if err != nil {
			return nil, err
		}
		out = append(out, f.name+t)
	}
	return out, nil
}

func (r *ExtractRequest) check() error {
	r.Strip = strings.TrimRight(r.Strip, "/")
	switch {
	case r.Folder == "":
		return usage("folder", r.Folder)
	case r.Lowercase && r.Uppercase:
		return usage("case", "--lowercase --uppercase")
	case r.Force && r.Existing != "":
		return usage("existing", "--force --existing")
	case r.Existing != "" && !slices.Contains([]string{ExistingSkip, ExistingUpdate, ExistingFreshen}, r.Existing):
		return usage("existing", r.Existing)
	case r.Strip != "" && !filepath.IsLocal(r.Strip):
		return usage("strip", r.Strip)
	}
	info, err := os.Stat(r.Folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		dir, _ := filepath.Split(strings.TrimRight(r.Folder, "/"))
		if dir == "" {
			dir = "."
		}
		if !isFolder(dir) {
			return usage("folder", r.Folder)
		}
	case err != nil:
		return outputError(r.Folder, err)
	case !info.IsDir():
		return fail(CodeOutputExists, r.Folder)
	}
	return nil
}

// rename gives the name of a file on the disk, as -ap and e change it. The listing already has the new case.
func (r *ExtractRequest) rename(name string) string {
	if r.Strip != "" {
		name = strings.TrimPrefix(name, r.Strip+"/")
	}
	if r.Flat {
		name = path.Base(name)
	}
	return name
}

// plan lists what the filters select, and refuses each entry that could leave the folder.
func (c *Client) plan(req *ExtractRequest) (Listing, []string, error) {
	switches, err := req.filters()
	if err != nil {
		return Listing{}, nil, err
	}
	l, _, err := c.list(req.Archive, switches, req.Entries, req.KeepBroken)
	if err != nil {
		return l, nil, err
	}
	left := func(e Entry) bool {
		old := e.Version > 0 && !req.Versions && !slices.Contains(req.Entries, e.Path)
		return old || req.SkipLinks && e.Kind == KindLink
	}
	l.Entries = slices.DeleteFunc(l.Entries, left)
	folder := func(e Entry) bool { return e.Kind == KindFolder }
	if len(l.Entries) == 0 || req.Flat && !slices.ContainsFunc(l.Entries, func(e Entry) bool { return !folder(e) }) {
		return l, nil, fail(CodeEntryNotFound, cmp.Or(strings.Join(req.Entries, " "), "*"))
	}
	// unrar exits 0 when only some of the names match.
	for _, name := range req.Entries {
		if l.unclear(name) {
			return l, nil, usage("ambiguous", name)
		}
		if len(req.Entries) == 1 {
			break
		}
		if one, _, err := c.list(req.Archive, switches, []string{name}, req.KeepBroken); err != nil || len(slices.DeleteFunc(one.Entries, left)) == 0 {
			return l, nil, errors.Join(err, fail(CodeEntryNotFound, name))
		}
	}
	if !req.KeepBroken {
		if err := l.checkSizes(req.Archive); err != nil {
			return l, nil, err
		}
	}
	seen := map[string]bool{}
	for _, e := range l.Entries {
		if !filepath.IsLocal(e.Path) || leaves(e) {
			return l, nil, fail(CodeUnsafeEntry, e.Path)
		}
		if folder(e) {
			continue
		}
		name := req.rename(e.Path)
		if req.Existing != "" && seen[name] {
			return l, nil, usage("same_name", name)
		}
		seen[name] = true
	}
	if c.password == "" && l.Counts().Encrypted {
		return l, nil, fail(CodePasswordRequired, req.Archive)
	}
	return l, switches, nil
}

// leaves reports a target outside the folder. A ".." after a name could climb out through another link.
func leaves(e Entry) bool {
	switch e.Kind {
	case KindHardLink, KindReference:
		return !filepath.IsLocal(e.Target)
	case KindLink:
		rest := e.Target
		for strings.HasPrefix(rest, "../") {
			rest = rest[3:]
		}
		inner := rest != ".." && slices.Contains(strings.Split(rest, "/"), "..")
		return inner || filepath.IsAbs(e.Target) || !filepath.IsLocal(path.Join(path.Dir(e.Path), e.Target))
	}
	return false
}
