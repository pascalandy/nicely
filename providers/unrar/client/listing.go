package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The kinds of an entry. A reference is a copy of another file, stored once.
const (
	KindFile      = "file"
	KindFolder    = "folder"
	KindLink      = "link"
	KindHardLink  = "hardlink"
	KindReference = "reference"
	service       = "service"
)

var kinds = map[string]string{
	"File": KindFile, "Directory": KindFolder, "Unix symbolic link": KindLink, "Windows symbolic link": KindLink,
	"NTFS junction point": KindLink, "Hard link": KindHardLink, "File reference": KindReference, "Service": service,
}

// Entry is one entry of an archive. Version is above 0 for an old version of a file. Modified is in local time.
type Entry struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Target     string `json:"target,omitempty"`
	Size       int64  `json:"size"`
	Packed     int64  `json:"packed"`
	Modified   string `json:"modified,omitempty"`
	Attributes string `json:"attributes,omitempty"`
	CRC32      string `json:"crc32,omitempty"`
	Version    int64  `json:"version,omitempty"`
	Encrypted  bool   `json:"encrypted"`
	// split is set while the content goes on in the next volume. stored marks a file without compression.
	split, stored bool
}

// Listing is the content of an archive.
type Listing struct {
	Format, Comment string
	// Solid, Locked, and NamesEncrypted are the marks of the archive itself.
	Solid, Locked, NamesEncrypted bool
	// Volumes holds the path of each file of a set, or of the one archive.
	Volumes []string
	Entries []Entry
	details []string
}

// checkSizes finds a declared size that differs from the content of a stored file, where unrar 7.30 still exits 0.
// Encryption fills up the last block, so there the content can only be too short.
func (l Listing) checkSizes(archive string) error {
	for _, e := range l.Entries {
		if e.Kind == KindFile && e.stored && (e.Packed < e.Size || !e.Encrypted && e.Packed > e.Size) {
			return fail(CodeInvalidArchive, archive)
		}
	}
	return nil
}

// Counts adds up the entries.
type Counts struct {
	Files, Folders, Links, Versions int
	Bytes, Packed                   int64
	Encrypted                       bool
}

// Counts counts a hard link and a reference as files.
func (l Listing) Counts() Counts {
	var n Counts
	for _, e := range l.Entries {
		switch e.Kind {
		case KindFolder:
			n.Folders++
		case KindLink:
			n.Links++
		default:
			n.Files++
		}
		if e.Version > 0 {
			n.Versions++
		}
		n.Bytes, n.Packed, n.Encrypted = n.Bytes+e.Size, n.Packed+e.Packed, n.Encrypted || e.Encrypted
	}
	return n
}

// List reads a whole archive with its comment, from the first volume on.
func (c *Client) List(archive string) (Listing, error) {
	l, bare, err := c.list(archive, nil, nil, false)
	if err != nil {
		return l, err
	}
	var switches []string
	if len(l.Volumes) > 1 {
		switches = []string{"-v"}
	}
	r, err := c.run(nil, "lt", switches, archive)
	if err != nil {
		return l, err
	}
	if r.exit != 0 {
		return l, c.mapFailure(archive, r) // The first listing left the comment out, so the comment is damaged.
	}
	full := body(string(r.stdout))
	if full == bare {
		return l, nil
	}
	// A comment can hold any text, so only the difference between both listings gives it.
	text, marked := strings.CutPrefix(full, "Archive comment:\n")
	text, same := strings.CutSuffix(text, bare)
	if !marked || !same {
		return l, broken("unrar comment")
	}
	l.Comment = strings.TrimRight(text, "\n")
	return l, nil
}

// list reads the technical listing of the entries that the switches and the masks select.
// A tolerant call accepts damage, for a caller that wants to save what is left.
func (c *Client) list(archive string, switches, masks []string, tolerant bool) (Listing, string, error) {
	if err := checkArchive(archive); err != nil {
		return Listing{}, "", err
	}
	switches = append([]string{"-c-"}, switches...)
	r, err := c.run(nil, "lt", switches, archive, masks...)
	if err != nil {
		return Listing{}, "", err
	}
	// -v follows a set. Without a set, unrar looks for the next volume of an empty archive.
	if inSet.Match(r.stdout) {
		switches = append(switches, "-v")
		if r, err = c.run(nil, "lt", switches, archive, masks...); err != nil {
			return Listing{}, "", err
		}
	}
	accepted := r.exit == 0 || tolerant && (r.exit == 1 || r.exit == 3)
	if text := strings.TrimSpace(body(string(r.stdout))); !accepted || strings.HasSuffix(text, " is not RAR archive") && !strings.Contains(text, "\n") {
		return Listing{}, "", c.mapFailure(archive, r)
	}
	text := body(string(r.stdout))
	l, err := parseListing(text)
	if err != nil {
		return l, "", err
	}
	if slices.ContainsFunc(l.details, func(d string) bool { return strings.HasPrefix(d, "volume ") && d != "volume 1" }) {
		return l, "", usage("first_volume", archive)
	}
	table, err := c.run(nil, "l", switches, archive, masks...)
	if err != nil {
		return l, "", err
	}
	if !l.agrees(string(table.stdout)) {
		return l, "", broken("unrar listing")
	}
	if tolerant {
		return l, text, nil
	}
	l.Volumes[0] = archive
	return l, text, l.checkEnds()
}

// body drops the banner.
func body(text string) string {
	_, rest, _ := strings.Cut(strings.TrimLeft(text, "\n"), "\n")
	return strings.TrimLeft(rest, "\n")
}

var (
	key     = regexp.MustCompile(`^ *([A-Za-z][A-Za-z0-9 -]*): (.*)$`)
	inSet   = regexp.MustCompile(`(?m)^Details: .*, volume \d+`)
	numbers = regexp.MustCompile(`^ *(\d+) +(\d+)$`)
)

const (
	nameKey = "        Name: "
	typeKey = "\n        Type: "
)

// parseListing reads the output of lt. A name can hold a line break, so it ends only at the next key.
func parseListing(text string) (Listing, error) {
	l := Listing{Entries: []Entry{}}
	first := false // The next entry is the first one of its volume.
	for text = strings.TrimLeft(text, "\n"); text != ""; text = strings.TrimLeft(text, "\n") {
		if rest, ok := strings.CutPrefix(text, "Archive: "); ok {
			path, rest, found := strings.Cut(rest, "\nDetails: ")
			details, rest, _ := strings.Cut(rest, "\n")
			if !found || details == "" {
				return l, broken("unrar listing header")
			}
			if len(l.Volumes) == 0 {
				l.describe(strings.Split(details, ", "))
			}
			l.Volumes, first, text = append(l.Volumes, path), true, rest
			continue
		}
		rest, ok := strings.CutPrefix(text, nameKey)
		name, rest, found := strings.Cut(rest, typeKey)
		if !ok || !found || len(l.Volumes) == 0 {
			return l, broken("unrar listing line")
		}
		keys, rest, _ := strings.Cut(rest, "\n\n")
		text = rest
		e, err := entryOf(name, strings.Split(strings.TrimSuffix(keys, "\n"), "\n"))
		if err != nil {
			return l, err
		}
		if e.Kind == service {
			continue
		}
		if n := len(l.Entries); first && n > 0 && l.Entries[n-1].split && l.Entries[n-1].Path == e.Path {
			e.Packed += l.Entries[n-1].Packed
			l.Entries[n-1] = e
		} else {
			l.Entries = append(l.Entries, e)
		}
		first = false
	}
	if len(l.Volumes) == 0 {
		return l, broken("unrar listing header")
	}
	return l, nil
}

func (l *Listing) describe(details []string) {
	l.Format, l.details = details[0], details[1:]
	l.Solid, l.Locked = slices.Contains(details, "solid"), slices.Contains(details, "lock")
	l.NamesEncrypted = slices.Contains(details, "encrypted headers")
}

func entryOf(name string, lines []string) (Entry, error) {
	e := Entry{Path: name, Kind: kinds[lines[0]]}
	if e.Kind == "" {
		return e, broken("unrar entry type")
	}
	var err error
	number := func(raw string) int64 {
		n, bad := strconv.ParseInt(raw, 10, 64)
		if bad != nil || n < 0 {
			err = broken("unrar entry number")
		}
		return n
	}
	for _, line := range lines[1:] {
		m := key.FindStringSubmatch(line)
		if m == nil {
			return e, broken("unrar entry line")
		}
		switch m[1] {
		case "Target":
			e.Target = m[2]
		case "Size":
			e.Size = number(m[2])
		case "Packed size":
			e.Packed = number(m[2])
		case "mtime":
			e.Modified, _, _ = strings.Cut(m[2], ",")
		case "Attributes":
			e.Attributes = m[2]
		case "CRC32":
			e.CRC32 = m[2]
		case "Flags":
			e.Encrypted = strings.Contains(m[2], "encrypted")
		case "Compression":
			e.stored = slices.Contains(strings.Fields(m[2]), "-m0")
		case "File version":
			e.Version = number(m[2])
		}
		e.split = e.split || strings.HasPrefix(m[1], "Pack-")
	}
	return e, err
}

// agrees compares the entries with the last line of the table of l. A name that forges a key changes one of the two.
func (l Listing) agrees(table string) bool {
	lines := strings.Split(strings.TrimRight(table, "\n"), "\n")
	last := lines[len(lines)-1]
	if len(l.Entries) == 0 && (strings.TrimSpace(last) == "0 files" || strings.HasPrefix(last, "Details: ")) {
		return true
	}
	m := numbers.FindStringSubmatch(last)
	return m != nil && m[1] == strconv.FormatInt(l.Counts().Bytes, 10) && m[2] == strconv.Itoa(len(l.Entries))
}

// unclear reports a mask that is also the full name of an entry. unrar stops at that entry, or takes more, by their order.
func (l Listing) unclear(name string) bool {
	return strings.ContainsAny(name, "*?") && len(l.Entries) > 1 && slices.ContainsFunc(l.Entries, func(e Entry) bool { return e.Path == name })
}
