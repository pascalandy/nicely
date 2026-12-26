package client

import (
	"context"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is one member of an archive, as its helper lists it.
type Entry struct {
	Archive string `json:"archive"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Size    int64  `json:"size"`
	Target  string `json:"target,omitempty"`
}

var (
	// tar: -rw-r--r-- me/me  2 2026-12-25 22:38 d/sub/x
	tarLine = regexp.MustCompile(`^([-dlhbcpCs])\S{9,}\s+\S.*?\s+(\d+|\d+,\d+) \d{4}-\d\d-\d\d \d\d:\d\d (.+)$`)
	// cpio: -rw-r--r--   1 me   me   4 Dec 25 22:38 d/a.txt
	cpioLine = regexp.MustCompile(`^([-dlbcpCs])\S{9,}\s+\d+\s+\S+\s+\S+\s+(\d+|\d+,\s*\d+) [A-Z][a-z]{2} [ \d]\d (?:\d\d:\d\d| \d{4}) (.+)$`)
	// ar: rw-r--r-- 0/0  5 Jan  1 00:00 1970 solo.txt
	arLine = regexp.MustCompile(`^()[-r][-w]\S{7}\s+\d+/\d+\s+(\d+) [A-Z][a-z]{2} [ \d]\d \d\d:\d\d \d{4} (.+)$`)
	// unzip:   5  2026-12-25 22:38   solo.txt
	zipLine = regexp.MustCompile(`^()\s*(\d+)\s+\S+\s+\d\d:\d\d\s{3}(.+)$`)
	field   = regexp.MustCompile(`^\s*([A-Z][A-Za-z ]*?)(?: =|:) ?(.*)$`)
	escape  = regexp.MustCompile(`\\([0-7]{3}|[abfnrtv\\])`)
)

var kinds = map[string]string{"": KindFile, "-": KindFile, "C": KindFile, "d": KindFolder, "l": KindLink, "h": KindHardlink}

// list reads the members of an archive.
func (c *Client) list(ctx context.Context, call provider.Call, a archive) ([]Entry, error) {
	if a.f.stream() {
		return nil, fail(CodeUnsupported, "no_list", a.path)
	}
	args := map[string][]string{
		"zip": {"--quiet", "--quiet"}, "rar": {"--verbosity=3"}, "7z": {"--format-option=-slt", "--format-option=-ba"},
	}[a.f.shape]
	text, err := c.run(ctx, call, a.path, nil, append(args, "--list", "--format="+a.f.name, "--", a.abs)...)
	if err != nil {
		return nil, err
	}
	entries, ok := parse(a.f.shape, text)
	if !ok {
		return nil, errShape(a.path, "unexpected listing")
	}
	if a.f.shape == "zip" {
		if err := zipLinks(a.path, entries); err != nil {
			return nil, err
		}
	}
	for i := range entries {
		entries[i].Archive = a.path
	}
	return entries, nil
}

func parse(shape, text string) ([]Entry, bool) {
	entries := []Entry{}
	if text = strings.TrimSuffix(text, "\n"); text == "" {
		return entries, true
	}
	if shape == "7z" || shape == "rar" {
		return parseBlocks(shape, text)
	}
	line := map[string]*regexp.Regexp{"tar": tarLine, "cpio": cpioLine, "ar": arLine, "zip": zipLine}[shape]
	for text := range strings.SplitSeq(text, "\n") {
		at := line.FindStringSubmatch(text)
		if at == nil && shape == "cpio" && len(entries) > 0 {
			// cpio prints a line end inside a name as it is.
			entries[len(entries)-1].Name += "\n" + text
			continue
		}
		if at == nil {
			return nil, false
		}
		e := Entry{Kind: kinds[at[1]], Name: at[3]}
		if e.Kind == "" {
			e.Kind = KindSpecial
		} else {
			var err error
			if e.Size, err = strconv.ParseInt(at[2], 10, 64); err != nil {
				return nil, false
			}
		}
		switch {
		case e.Kind == KindLink:
			e.Name, e.Target, _ = strings.Cut(e.Name, " -> ")
			e.Size = 0
		case e.Kind == KindHardlink:
			e.Name, e.Target, _ = strings.Cut(e.Name, " link to ")
		case shape == "zip" && strings.HasSuffix(e.Name, "/"):
			e.Kind = KindFolder
		}
		if shape == "tar" {
			e.Name, e.Target = unescape(e.Name), unescape(e.Target)
		}
		entries = append(entries, e)
	}
	return entries, true
}

// unescape reads the escapes that GNU tar puts in a name.
func unescape(name string) string {
	return escape.ReplaceAllStringFunc(name, func(s string) string {
		if at := strings.IndexByte("abfnrtv\\", s[1]); at >= 0 {
			return "\a\b\f\n\r\t\v\\"[at : at+1]
		}
		n, _ := strconv.ParseUint(s[1:], 8, 8)
		return string([]byte{byte(n)})
	})
}

// parseBlocks reads the technical listings of 7z and unrar, which give one field per line.
func parseBlocks(shape, text string) ([]Entry, bool) {
	entries := []Entry{}
	first := map[string]string{"7z": "Path", "rar": "Name"}[shape]
	for line := range strings.SplitSeq(text, "\n") {
		at := field.FindStringSubmatch(line)
		if at == nil {
			continue
		}
		if at[1] == first {
			entries = append(entries, Entry{Name: at[2], Kind: KindFile})
			continue
		}
		if len(entries) == 0 {
			continue
		}
		e := &entries[len(entries)-1]
		switch at[1] {
		case "Size":
			// 7z leaves the size of some folders empty.
			var err error
			if e.Size, err = strconv.ParseInt(at[2], 10, 64); err != nil && at[2] != "" {
				return nil, false
			}
		case "Target":
			e.Target = at[2]
		case "Type":
			switch at[2] {
			case "Directory":
				e.Kind = KindFolder
			case "Unix symbolic link", "Windows symbolic link", "NTFS junction point":
				e.Kind = KindLink
			case "Hard link", "File reference":
				e.Kind = KindHardlink
			}
		case "Attributes":
			// 7z gives the letters of Windows, such as RD for a read-only folder, then the mode of Unix.
			letters, mode, _ := strings.Cut(at[2], " ")
			if shape == "7z" && strings.Contains(letters, "D") {
				e.Kind = KindFolder
			} else if shape == "7z" && strings.HasPrefix(mode, "l") {
				e.Kind = KindLink
			}
		}
	}
	return entries, len(entries) > 0
}

// safe refuses a listing whose extraction could write outside the folder, before atool runs.
func (a archive) safe(entries []Entry) error {
	unsafe := func(name string) error {
		e := fail(CodeUnsafeArchive, "unsafe_archive", a.path)
		e.Detail = name
		return e
	}
	folders, links, files := map[string]bool{".": true}, map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		name := path.Clean(e.Name)
		if path.IsAbs(e.Name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains("/"+e.Name+"/", "/../") || e.Kind == KindSpecial {
			return unsafe(e.Name)
		}
		for up := path.Dir(name); up != "."; up = path.Dir(up) {
			if links[up] {
				return unsafe(e.Name)
			}
		}
		if a.f.shape == "cpio" && !folders[path.Dir(name)] {
			return fail(CodeUnsupported, "no_parent", a.path)
		}
		// tar strips the start of a target that leaves the folder, so only a member that came before is a safe one.
		target := path.Clean(e.Target)
		if e.Kind == KindHardlink && !files[target] {
			return unsafe(e.Name)
		}
		// A helper could follow the first link when a later member has the same name.
		link := e.Kind == KindLink || e.Kind == KindHardlink && links[target]
		if links[name] && !link {
			return unsafe(e.Name)
		}
		folders[name], links[name] = e.Kind == KindFolder, link
		files[name] = e.Kind != KindFolder
	}
	return nil
}
