package client

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Read returns what one session of an image holds. Zero is the newest session.
func (c Client) Read(ctx context.Context, call provider.Call, image string, session int64) (*Image, error) {
	if err := c.ready(ctx, call); err != nil {
		return nil, err
	}
	if session < 0 {
		return nil, refuse(SessionNotFound, number(session))
	}
	return c.readImage(ctx, call, image, image, session)
}

// Matching returns the entries at or below a path. pattern filters their last name.
func (c Client) Matching(ctx context.Context, call provider.Call, image, wanted, pattern string, session int64) (*Image, []string, error) {
	im, err := c.Read(ctx, call, image, session)
	if err != nil {
		return nil, nil, err
	}
	root, _, err := im.find(wanted)
	if err != nil {
		return nil, nil, err
	}
	if pattern == endOfList {
		return nil, nil, refuse(BadValue, pattern)
	}
	args := []string{"-find", root}
	if pattern != "" {
		args = append(args, "-name", pattern)
	}
	about := root
	if session != 0 {
		about = number(session)
	}
	text, err := c.exec(ctx, call, image, about, load(session), input(image), list(args[0], args[1:]...))
	if err != nil {
		return nil, nil, err
	}
	names := []string{}
	for _, line := range lines(text) {
		name, rest, ok := quoted(line)
		if _, known := im.Nodes[name]; !ok || rest != "" || !known {
			return nil, nil, broken("unknown line of a search")
		}
		names = append(names, name)
	}
	return im, names, nil
}

// Usage is the size of a folder with all that it holds.
type Usage struct {
	Path  string
	Bytes int64
}

var usageRow = regexp.MustCompile(`^ *(\d+) (.+)$`)

// Usage sums the content below each folder. xorriso counts in KiB. The last row is the path itself.
func (c Client) Usage(ctx context.Context, call provider.Call, image, wanted string) ([]Usage, error) {
	im, err := c.Read(ctx, call, image, 0)
	if err != nil {
		return nil, err
	}
	root, _, err := im.find(wanted)
	if err != nil {
		return nil, err
	}
	text, err := c.exec(ctx, call, image, root, input(image), list("-du", root))
	if err != nil {
		return nil, err
	}
	var rows []Usage
	for _, line := range lines(text) {
		fields := usageRow.FindStringSubmatch(line)
		if fields == nil {
			return nil, broken("unknown line of a usage report")
		}
		size, sizeErr := strconv.ParseInt(fields[1], 10, 64)
		name, rest, ok := quoted(fields[2])
		if sizeErr != nil || !ok || rest != "" {
			return nil, broken("unknown line of a usage report")
		}
		rows = append(rows, Usage{name, size * 1024})
	}
	if len(rows) == 0 || rows[len(rows)-1].Path != root {
		return nil, broken("a usage report without its total")
	}
	return rows, nil
}

// Health tells how much of an image is readable.
type Health struct {
	Good, Bad, Untested, Missing int64
	// TagsMatched and TagsFailed count the checksums of whole sessions.
	TagsMatched, TagsFailed int
}

// Check reads each block of an image. It also accepts a cut image, and counts what is missing.
func (c Client) Check(ctx context.Context, call provider.Call, image string) (Health, error) {
	if err := c.ready(ctx, call); err != nil {
		return Health{}, err
	}
	blocks, err := claimedBlocks(image)
	if err != nil {
		return Health{}, err
	}
	info, err := os.Stat(image)
	if err != nil {
		return Health{}, fileError(err, image, "")
	}
	health := Health{Missing: max(0, blocks-info.Size()/blockSize)}
	// A cut image makes xorriso report a failure, or load nothing, so only a fatal event may stop it.
	ended, err := c.start(ctx, call, image, "FATAL", []string{"-md5", "on"}, input(image), list("-check_media"))
	if err != nil {
		return Health{}, err
	}
	for _, line := range lines(string(ended.Stdout)) {
		label, value, _ := strings.Cut(line, ":")
		words := strings.Split(value, ",")
		if len(words) != 3 {
			continue
		}
		size, sizeErr := strconv.ParseInt(strings.TrimSpace(words[1]), 10, 64)
		quality := strings.TrimSpace(words[2])
		switch label = strings.TrimSpace(label); {
		case label != "Media region" && label != "MD5 tag range":
		case sizeErr != nil || quality == "":
			return Health{}, broken("unknown region")
		case label == "MD5 tag range" && quality == "+ md5_match":
			health.TagsMatched++
		case label == "MD5 tag range":
			health.TagsFailed++
		case quality[0] == '+':
			health.Good += size
		case quality[0] == '-':
			health.Bad += size
		default:
			health.Untested += size
		}
	}
	if health.Missing == 0 && (health.Good+health.Bad == 0 || ended.Exit != 0) {
		return Health{}, failure(image, ended.Stderr)
	}
	return health, nil
}

// Checksums tells how the stored files compare with their recorded MD5 checksums.
type Checksums struct {
	Recorded   bool
	Mismatched []string
}

// Verify compares each file at or below a path with the checksum that its image records.
func (c Client) Verify(ctx context.Context, call provider.Call, image, wanted string) (Checksums, error) {
	im, err := c.Read(ctx, call, image, 0)
	if err != nil {
		return Checksums{}, err
	}
	root, _, err := im.find(wanted)
	if err != nil {
		return Checksums{}, err
	}
	return c.checksums(ctx, call, image, 0, root)
}

// sound refuses stored content that differs from its recorded checksum. xorriso itself copies it, and exits 0.
func (c Client) sound(ctx context.Context, call provider.Call, image string, session int64, roots ...string) error {
	found, err := c.checksums(ctx, call, image, session, roots...)
	if err == nil && len(found.Mismatched) > 0 {
		return refuse(DamagedContent, found.Mismatched[0])
	}
	return err
}

func (c Client) checksums(ctx context.Context, call provider.Call, image string, session int64, roots ...string) (Checksums, error) {
	text, err := c.exec(ctx, call, image, image, []string{"-md5", "on"}, load(session), input(image), list("-check_md5_r", append([]string{"ALL"}, roots...)...))
	if err != nil {
		return Checksums{}, err
	}
	found, ended := Checksums{Recorded: true, Mismatched: []string{}}, false
	for _, line := range lines(text) {
		name, mismatch := strings.CutPrefix(line, "MD5 MISMATCH: ")
		switch {
		case mismatch:
			plain, rest, ok := quoted(name)
			if !ok || rest != "" {
				return Checksums{}, broken("unknown mismatch")
			}
			found.Mismatched = append(found.Mismatched, plain)
		case strings.HasPrefix(line, "File contents and their MD5 checksums match."), strings.HasPrefix(line, "Mismatch detected"):
			ended = true
		case strings.HasPrefix(line, "Not a single file with MD5 checksum was found."):
			ended, found.Recorded = true, false
		}
	}
	if !ended || strings.Contains(text, "Mismatch detected") != (len(found.Mismatched) > 0) {
		return Checksums{}, broken("no result of the checksums")
	}
	return found, nil
}

// Difference is one way in which a local file differs from its entry.
type Difference struct{ Path, Kind string }

var (
	differenceRow = regexp.MustCompile(`^(\S) (['"].*) +\((DISK|ISO)\) : (.+)$`)
	// kinds maps the word of xorriso. The time of the last status change always differs, so it is left out.
	kinds = map[string]string{
		"st_mode": "mode", "st_uid": "owner", "st_gid": "group", "st_size": "size", "st_mtime": "modified",
		"st_atime": "accessed", "st_ctime": "", "content": "content", "type": "type", "link": "link",
	}
	contentKinds = []string{"size", "content", "type", "link", "missing_on_disk", "missing_in_image", "other"}
)

// Compare compares a local file or folder with an entry.
func (c Client) Compare(ctx context.Context, call provider.Call, image, local, wanted string) (differences []Difference, sameContent bool, err error) {
	im, err := c.Read(ctx, call, image, 0)
	if err != nil {
		return nil, false, err
	}
	root, _, err := im.find(wanted)
	if err != nil {
		return nil, false, err
	}
	if err := guard(local); err != nil {
		return nil, false, err
	}
	if _, err := readLocal(ctx, local, nil); err != nil {
		return nil, false, err
	}
	text, err := c.exec(ctx, call, image, local, input(image), []string{"-compare_r", local, root})
	if err != nil {
		return nil, false, err
	}
	report := lines(text)
	if len(report) == 0 {
		return nil, false, broken("no result of the comparison")
	}
	last := report[len(report)-1]
	if last != "Both file objects match as far as expectable." && last != "Differences detected." {
		return nil, false, broken("no result of the comparison")
	}
	differences, sameContent = []Difference{}, true
	for _, line := range report[:len(report)-1] {
		fields := differenceRow.FindStringSubmatch(line)
		if fields == nil {
			return nil, false, broken("unknown difference")
		}
		name, rest, ok := quoted(fields[2])
		if !ok || strings.TrimSpace(rest) != "" {
			return nil, false, broken("unknown difference")
		}
		word, _, _ := strings.Cut(fields[4], ":")
		kind, known := kinds[strings.ToLower(strings.TrimSpace(word))]
		switch {
		case fields[1] == "?" && fields[3] == "DISK":
			kind = "missing_on_disk"
		case fields[1] == "?":
			kind = "missing_in_image"
		case !known:
			kind = "other"
		case kind == "":
			continue
		}
		differences = append(differences, Difference{name, kind})
		sameContent = sameContent && !slices.Contains(contentKinds, kind)
	}
	return differences, sameContent, nil
}

// MountCommand returns the command that a person can run to mount an image. It mounts nothing.
func (c Client) MountCommand(ctx context.Context, call provider.Call, image, folder string) (string, error) {
	if _, err := c.Read(ctx, call, image, 0); err != nil {
		return "", err
	}
	if folder == "" || strings.ContainsAny(folder, "\x00\n") {
		return "", refuse(BadFolder, folder)
	}
	if err := guard(folder); err != nil {
		return "", err
	}
	text, err := c.exec(ctx, call, image, image, input(image), []string{"-mount_cmd", "indev", "auto", "", folder})
	if err != nil {
		return "", err
	}
	command := strings.TrimSpace(text)
	if !strings.HasPrefix(command, "mount") || strings.Contains(command, "\n") {
		return "", broken("no mount command")
	}
	return command, nil
}
