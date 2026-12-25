package client

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Kind is the type of a listed member.
type Kind string

// Kinds of members. Other covers what tar can list and this provider never writes, such as a device.
const (
	KindFile     Kind = "file"
	KindFolder   Kind = "directory"
	KindSymlink  Kind = "symlink"
	KindHardLink Kind = "hardlink"
	KindLabel    Kind = "label"
	KindOther    Kind = "other"
)

var kinds = map[byte]Kind{
	'-': KindFile, 'C': KindFile, 'd': KindFolder, 'l': KindSymlink, 'h': KindHardLink, 'V': KindLabel,
}

// Entry is one member of a listing.
type Entry struct {
	Name, Target string
	Kind         Kind
	Mode         string
	Size         int64
	Modified     time.Time
}

// row is one member. tar cuts the zeros that end a fraction of a second, and fills the column with spaces.
var row = regexp.MustCompile(`^block \d+: (\S)([-rwxsStT]{9}) +\d+/\d+ +(\d+(?:,\d+)?) (\d+-\d\d-\d\d) (\d\d:\d\d:\d\d(?:\.\d+)?) +(".*)$`)

// lastRow is what tar prints in place of a member at the end of an archive.
var lastRow = regexp.MustCompile(`^block (\d+): \*\* (?:Block of NULs|End of File) \*\*$`)

// List reads the members of an archive in their order.
func (c Client) List(ctx context.Context, call provider.Call, archive string) ([]Entry, error) {
	if err := c.ready(ctx, call); err != nil {
		return nil, err
	}
	return c.list(ctx, call, archive)
}

func (c Client) list(ctx context.Context, call provider.Call, archive string) ([]Entry, error) {
	if err := checkArchive(archive); err != nil {
		return nil, err
	}
	args := append([]string{"--list", "--verbose", "--block-number", "--quoting-style=c", "--full-time", "--utc", "--numeric-owner"}, archiveFlag(archive)...)
	ended, err := c.exec(ctx, call, archive, args)
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, failure(archive, ended.Stderr)
	}
	entries, end := []Entry{}, int64(-1)
	for line := range strings.Lines(string(ended.Stdout)) {
		if last := lastRow.FindStringSubmatch(strings.TrimSuffix(line, "\n")); last != nil {
			if end, err = strconv.ParseInt(last[1], 10, 64); err != nil {
				return nil, broken("unknown end of a listing")
			}
			continue
		}
		entry, ok := parseRow(strings.TrimSuffix(line, "\n"))
		if !ok {
			return nil, broken("unknown line of a listing")
		}
		entries = append(entries, entry)
	}
	if end < 0 {
		return nil, broken("a listing has no end")
	}
	return entries, checkEnd(archive, end*blockSize)
}

func parseRow(line string) (Entry, bool) {
	fields := row.FindStringSubmatch(line)
	if fields == nil {
		return Entry{}, false
	}
	kind, known := kinds[fields[1][0]]
	if !known {
		kind = KindOther
	}
	entry := Entry{Kind: kind, Mode: fields[2]}
	if !strings.Contains(fields[3], ",") {
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			return Entry{}, false
		}
		entry.Size = size
	}
	// A year can have more or less than four digits, which time.Parse refuses.
	year, date, _ := strings.Cut(fields[4], "-")
	years, err := strconv.Atoi(year)
	if err != nil {
		return Entry{}, false
	}
	modified, err := time.Parse(time.RFC3339Nano, "2000-"+date+"T"+fields[5]+"Z")
	if err != nil {
		return Entry{}, false
	}
	entry.Modified = time.Date(years, modified.Month(), modified.Day(), modified.Hour(), modified.Minute(), modified.Second(), modified.Nanosecond(), time.UTC)
	name, rest, ok := cString(fields[6])
	if !ok {
		return Entry{}, false
	}
	entry.Name = name
	separator := map[Kind]string{KindSymlink: " -> ", KindHardLink: " link to "}[kind]
	if separator == "" {
		return entry, rest == "" || kind == KindLabel || kind == KindOther
	}
	target, found := strings.CutPrefix(rest, separator)
	if !found {
		return Entry{}, false
	}
	entry.Target, rest, ok = cString(target)
	return entry, ok && rest == ""
}

// cString reads the C string that starts text.
func cString(text string) (value, rest string, ok bool) {
	if !strings.HasPrefix(text, `"`) {
		return "", "", false
	}
	var body strings.Builder
	for i := 1; i < len(text); i++ {
		switch {
		case text[i] == '\\' && i+1 < len(text):
			body.WriteString(text[i : i+2])
			i++
		case text[i] == '"':
			value, err := strconv.Unquote(`"` + body.String() + `"`)
			return value, text[i+1:], err == nil
		default:
			body.WriteByte(text[i])
		}
	}
	return "", "", false
}

// Difference is one way in which a member differs from its file.
type Difference struct{ Name, Kind string }

// Comparison reports how an archive differs from a folder.
type Comparison struct {
	Differences []Difference
	// SameContent ignores a difference of time, mode, or owner alone.
	SameContent bool
}

// differences maps the text of tar to a kind. The value tells whether the content differs.
var differences = map[string]struct {
	kind    string
	content bool
}{
	"Mod time differs":  {"modified", false},
	"Mode differs":      {"mode", false},
	"Uid differs":       {"owner", false},
	"Gid differs":       {"group", false},
	"Size differs":      {"size", true},
	"Contents differ":   {"content", true},
	"File type differs": {"type", true},
	"Symlink differs":   {"link", true},
}

var missing = regexp.MustCompile(`^: (?:Warning: )?Cannot (?:stat|readlink): (?:No such file or directory|Not a directory)$`)

// Compare compares each member with the file of the same name below a folder.
func (c Client) Compare(ctx context.Context, call provider.Call, archive, folder string) (Comparison, error) {
	if err := c.ready(ctx, call); err != nil {
		return Comparison{}, err
	}
	entries, err := c.list(ctx, call, archive)
	if err != nil {
		return Comparison{}, err
	}
	for _, entry := range entries {
		if _, ok := localName(entry.Name); !ok {
			return Comparison{}, refuse(UnsafeMember, entry.Name)
		}
	}
	info, err := os.Stat(folder)
	if err != nil {
		return Comparison{}, fileError(err, folder, BadFolder)
	}
	if !info.IsDir() {
		return Comparison{}, refuse(BadFolder, folder)
	}
	args := append([]string{"--compare", "--quoting-style=c", "--directory=" + platform.FileArg(folder)}, archiveFlag(archive)...)
	ended, err := c.exec(ctx, call, archive, args)
	if err != nil {
		return Comparison{}, err
	}
	notes := messages(ended.Stderr)
	result, ok := parseComparison(string(ended.Stdout), notes)
	if !ok || (ended.Exit != 0) != (len(result.Differences) > 0) {
		// A missing file is a difference, so it never explains a failure.
		notes = slices.DeleteFunc(notes, func(line string) bool {
			_, rest, ok := cString(line)
			return ok && missing.MatchString(rest)
		})
		return Comparison{}, failure(archive, []byte(strings.Join(notes, "\n")))
	}
	return result, nil
}

func parseComparison(stdout string, stderr []string) (Comparison, bool) {
	result := Comparison{Differences: []Difference{}, SameContent: true}
	add := func(name, kind string, content bool) {
		result.Differences = append(result.Differences, Difference{name, kind})
		result.SameContent = result.SameContent && !content
	}
	for line := range strings.Lines(stdout) {
		name, rest, ok := cString(strings.TrimSuffix(line, "\n"))
		text, found := strings.CutPrefix(rest, ": ")
		if !ok || !found {
			return result, false
		}
		if strings.HasPrefix(text, "Not linked to ") {
			add(name, "link", true)
			continue
		}
		known, ok := differences[text]
		if !ok {
			return result, false
		}
		add(name, known.kind, known.content)
	}
	for _, line := range stderr {
		// tar exits 2 when a file stands where the archive has a folder, and ends with this line.
		if line == "" || line == "Exiting with failure status due to previous errors" {
			continue
		}
		name, rest, ok := cString(line)
		if !ok || !missing.MatchString(rest) {
			return result, false
		}
		add(name, "missing", true)
	}
	return result, true
}
