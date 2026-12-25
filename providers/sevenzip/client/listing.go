package client

import (
	"slices"
	"strconv"
	"strings"
)

// noHash makes 7z refuse a checksum file, which it otherwise opens as an archive of type Hash.
const noHash = "-stxHash"

// Entry is one entry of an archive. Size and Packed are -1 when the archive does not give them.
// Path is empty when the archive stores no name, such as an xz file.
type Entry struct {
	Path, Modified, CRC string
	Size, Packed        int64
	Folder, Encrypted   bool
}

// Listing is the content of an archive.
type Listing struct {
	// Type is the type that 7z found, such as 7z, zip, or tar. For a split archive, it is the type inside.
	Type string
	// Split is set for a set of volumes, even a set of one.
	Split bool
	// Volumes is 0 when 7z gives no number. A wim in one file has 1.
	Volumes int64
	// Prefixed is set when the archive starts after other data, as in a self-extracting program.
	Prefixed bool
	// Warnings is set when 7z reads the archive and still warns, such as about data after its end.
	Warnings bool
	Entries  []Entry
}

// List reads the technical listing, whose keys are stable, instead of the table for humans.
func (c *Client) List(path string) (Listing, error) {
	if err := checkInput(path, false); err != nil {
		return Listing{}, err
	}
	return c.list(path)
}

// streams holds the formats of one compressed stream. Their header proves neither the end of the file nor its size.
var streams = []string{"gzip", "bzip2", "xz", "lzma", "lzma86", "zstd", "Z"}

type counter int64

func (n *counter) Write(p []byte) (int, error) {
	*n += counter(len(p))
	return len(p), nil
}

// Show lists an archive for an answer. It decodes a compressed stream, so a cut file fails, and its size is the real one.
func (c *Client) Show(path string) (Listing, error) {
	l, err := c.List(path)
	if err != nil || len(l.Entries) != 1 || !slices.Contains(streams, l.Type) {
		return l, err
	}
	var size counter
	r, err := c.run(&size, "x", "-so", "-spd", noHash, "--", native(path))
	if err == nil && r.exit != 0 {
		err = mapFailure(path, r)
	}
	l.Entries[0].Size, l.Entries[0].CRC = int64(size), ""
	return l, err
}

func (c *Client) list(path string) (Listing, error) {
	r, err := c.must(path, "l", "-slt", noHash, "-spd", "--", native(path))
	if err != nil {
		return Listing{}, err
	}
	return parseListing(string(r.stdout))
}

// parseListing refuses any line that is not a key, a comment block, or a count of warnings.
// 7z replaces a line break in a name with an underscore, so a name cannot forge a key.
func parseListing(text string) (Listing, error) {
	head, body, found := strings.Cut(text, "\n----------\n")
	if !found {
		return Listing{}, broken("7z listing header")
	}
	var l Listing
	for line := range strings.Lines(head) {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " = ")
		switch key {
		case "Type":
			l.Type = value
			l.Split = l.Split || value == "Split"
		case "Volumes":
			l.Volumes, _ = strconv.ParseInt(value, 10, 64)
		case "Offset":
			l.Prefixed = true
		}
	}
	if l.Type == "" {
		return Listing{}, broken("7z listing type")
	}
	var fields map[string]string
	comment := false
	flush := func() error {
		if fields == nil {
			return nil
		}
		e, err := entryOf(fields)
		fields = nil
		l.Entries = append(l.Entries, e)
		return err
	}
	for line := range strings.Lines(body) {
		line = strings.TrimSuffix(line, "\n")
		key, value, pair := strings.Cut(line, " = ")
		switch {
		case comment:
			comment = line != "}"
		case line == "{":
			comment = true
		case line == "":
			if err := flush(); err != nil {
				return Listing{}, err
			}
		case pair:
			if fields == nil {
				fields = map[string]string{}
			}
			fields[key] = value
		case strings.HasPrefix(line, "Warnings: "), strings.HasPrefix(line, "Archives with Warnings: "):
			l.Warnings = true
		default:
			return Listing{}, broken("7z listing line")
		}
	}
	return l, flush()
}

func entryOf(fields map[string]string) (Entry, error) {
	if _, ok := fields["Size"]; !ok {
		return Entry{}, broken("7z listing entry")
	}
	// The first word holds one letter per attribute, such as RD for a folder that refuses writes.
	attributes, _, _ := strings.Cut(fields["Attributes"], " ")
	e := Entry{
		Path: fields["Path"], Modified: fields["Modified"], CRC: fields["CRC"], Encrypted: fields["Encrypted"] == "+",
		Folder: fields["Folder"] == "+" || strings.Contains(attributes, "D"),
	}
	for _, n := range []struct {
		key string
		dst *int64
	}{{"Size", &e.Size}, {"Packed Size", &e.Packed}} {
		*n.dst = -1
		if raw := fields[n.key]; raw != "" {
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || v < 0 {
				return Entry{}, broken("7z listing number")
			}
			*n.dst = v
		}
	}
	return e, nil
}

// Counts adds up the entries. An unknown size counts as 0.
func (l Listing) Counts() Counts {
	var n Counts
	for _, e := range l.Entries {
		if e.Folder {
			n.Folders++
			continue
		}
		n.Files++
		n.Bytes += max(e.Size, 0)
	}
	return n
}

// clear reports whether a file with content is stored without a password.
func (l Listing) clear() bool {
	return slices.ContainsFunc(l.Entries, func(e Entry) bool { return !e.Folder && e.Size > 0 && !e.Encrypted })
}

// Encrypted reports whether an entry needs a password.
func (l Listing) Encrypted() bool {
	return slices.ContainsFunc(l.Entries, func(e Entry) bool { return e.Encrypted })
}

// under reports whether path is name, or lies below the folder name, as 7z matches a literal name.
func under(path, name string) bool {
	return name != "" && (path == name || strings.HasPrefix(path, name+"/"))
}

// selected returns the entries of names, or every entry without names. Each name must match, because 7z exits 0 without a match.
func (l Listing) selected(names []string) ([]Entry, error) {
	if len(names) == 0 {
		return l.Entries, nil
	}
	for _, name := range names {
		if !l.holds(name) {
			return nil, fail(CodeEntryNotFound, name)
		}
	}
	var picked []Entry
	for _, e := range l.Entries {
		if slices.ContainsFunc(names, func(name string) bool { return under(e.Path, name) }) {
			picked = append(picked, e)
		}
	}
	return picked, nil
}

func (l Listing) holds(name string) bool {
	return slices.ContainsFunc(l.Entries, func(e Entry) bool { return under(e.Path, name) })
}

func (l Listing) paths() []string {
	paths := make([]string, 0, len(l.Entries))
	for _, e := range l.Entries {
		paths = append(paths, e.Path)
	}
	slices.Sort(paths)
	return paths
}
