package client

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Types of an entry, as the first letter of its listing. A catalog holds the list of boot images.
const (
	typeFile    = '-'
	typeFolder  = 'd'
	typeLink    = 'l'
	typeCatalog = 'e'
)

type extent struct{ start, blocks int64 }

// Node is one entry of an image.
type Node struct {
	Type         byte
	Mode         string
	Owner, Group int64
	Size         int64
	Target       string
	Modified     time.Time
	extents      []extent
	sum          [sha256.Size]byte
	// packed content is stored in the zisofs form, so sum covers other bytes than the listed size.
	packed bool
}

// Session is one ISO session of an image.
type Session struct {
	Number, Start, Blocks int64
	VolumeID              string
}

// BootImage is one El Torito boot image.
type BootImage struct {
	Number         int64
	Platform, Path string
	LoadSectors    int64
}

// Image is what one session of an image file holds.
type Image struct {
	VolumeID, VolumeSetID, Publisher, Preparer, Application, System string
	Created                                                         string
	Bytes                                                           int64
	Sessions                                                        []Session
	Boot                                                            []BootImage
	SystemArea                                                      []string
	Joliet, RockRidge                                               bool
	Names                                                           []string
	Nodes                                                           map[string]Node
}

// Platforms counts the boot images for BIOS and for EFI.
func (im *Image) Platforms() (bios, efi int) {
	for _, boot := range im.Boot {
		switch boot.Platform {
		case "BIOS":
			bios++
		case "UEFI":
			efi++
		}
	}
	return bios, efi
}

// Partitions counts the rows of the largest partition table.
func (im *Image) Partitions() int {
	mbr, gpt := 0, 0
	for _, line := range im.SystemArea {
		switch label, _, _ := strings.Cut(line, ":"); strings.TrimSpace(label) {
		case "MBR partition":
			mbr++
		case "GPT start and size":
			gpt++
		}
	}
	return max(mbr, gpt)
}

// layout is the part of the system area that a changed copy must keep. Sizes, addresses, and GUIDs change.
func (im *Image) layout() []string {
	var kept []string
	for _, line := range im.SystemArea {
		label, value, _ := strings.Cut(line, ":")
		words := strings.Fields(value)
		switch label = strings.TrimSpace(label); label {
		case "MBR partition":
			kept = append(kept, strings.Join(append([]string{label}, words[:min(3, len(words))]...), " "))
		case "GPT start and size", "APM start and size":
			kept = append(kept, strings.Join(append([]string{label}, words[:min(1, len(words))]...), " "))
		case "System area summary", "MBR partition path", "GPT partition path", "GPT type GUID", "APM partition type", "APM partition path":
			kept = append(kept, label+" "+strings.Join(words, " "))
		}
	}
	return kept
}

// load opens an older session of an image. Zero is the newest one.
func load(session int64) []string {
	if session == 0 {
		return nil
	}
	return []string{"-load", "session", strconv.FormatInt(session, 10)}
}

// readImage checks an image file, then reads its tree, its boot data, and the content of each file.
// subject is the path that the caller knows.
func (c Client) readImage(ctx context.Context, call provider.Call, path, subject string, session int64) (*Image, error) {
	if err := checkImage(path); err != nil {
		var refused *SubjectError
		if errors.As(err, &refused) {
			refused.Subject = subject
		}
		return nil, err
	}
	about := subject
	if session != 0 {
		about = strconv.FormatInt(session, 10)
	}
	mark := rand.Text()
	next := []string{"-print", mark}
	text, err := c.exec(ctx, call, subject, about, allAttributes, load(session), input(path), next,
		[]string{"-pvd_info"}, next, []string{"-toc"}, next,
		[]string{"-report_el_torito", "plain", "-report_system_area", "plain"}, next,
		[]string{"-assess_indev_features", "plain"}, next,
		list("-find", "/", "-exec", "lsdl"), next, list("-find", "/", "-exec", "show_time", "m"), next,
		list("-find", "/", "-exec", "report_lba"), next)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(text, mark+"\n")
	if len(parts) != 9 {
		return nil, broken("unknown report")
	}
	im := &Image{Nodes: map[string]Node{}}
	im.volume(lines(parts[1]))
	for _, read := range []error{
		im.sessions(lines(parts[2])), im.boot(lines(parts[3])), im.tree(lines(parts[5]), lines(parts[6]), lines(parts[7])),
	} {
		if read != nil {
			return nil, read
		}
	}
	for _, line := range lines(parts[4]) {
		im.Joliet = im.Joliet || line == "Indev feature: joliet=1"
		im.RockRidge = im.RockRidge || line == "Indev feature: rockridge=1"
	}
	return im, im.content(ctx, path, subject)
}

func (im *Image) volume(report []string) {
	im.VolumeID, im.VolumeSetID = field(report, "Volume Id"), field(report, "Volume Set Id")
	im.Publisher, im.Preparer = field(report, "Publisher Id"), field(report, "Preparer Id")
	im.Application, im.System = field(report, "App Id"), field(report, "System Id")
	if when, err := time.Parse("20060102150405", field(report, "Creation Time")[:min(14, len(field(report, "Creation Time")))]); err == nil {
		im.Created = when.Format(time.RFC3339)
	}
}

func (im *Image) sessions(report []string) error {
	for _, line := range report {
		rest, found := strings.CutPrefix(line, "ISO session  :")
		if !found {
			continue
		}
		words := strings.SplitN(rest, ",", 4)
		if len(words) != 4 {
			return broken("unknown session")
		}
		number, numberErr := strconv.ParseInt(strings.TrimSpace(words[0]), 10, 64)
		start, startErr := strconv.ParseInt(strings.TrimSpace(words[1]), 10, 64)
		blocks, blocksErr := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(words[2]), "s"), 10, 64)
		if err := errors.Join(numberErr, startErr, blocksErr); err != nil {
			return &RuntimeError{err}
		}
		im.Sessions = append(im.Sessions, Session{number, start, blocks, strings.TrimSpace(words[3])})
	}
	if len(im.Sessions) == 0 {
		return broken("an image without a session")
	}
	return nil
}

// boot reads the lines of both boot reports. Each line starts with its kind.
func (im *Image) boot(report []string) error {
	for _, line := range report {
		if !strings.HasPrefix(line, "El Torito ") {
			im.SystemArea = append(im.SystemArea, line)
			continue
		}
		label, value, _ := strings.Cut(line, ":")
		words := strings.Fields(value)
		switch strings.TrimSpace(label) {
		case "El Torito boot img":
			if len(words) != 8 {
				return broken("unknown boot image")
			}
			number, numberErr := strconv.ParseInt(words[0], 10, 64)
			sectors, sectorsErr := strconv.ParseInt(words[6], 10, 64)
			if err := errors.Join(numberErr, sectorsErr); err != nil {
				return &RuntimeError{err}
			}
			im.Boot = append(im.Boot, BootImage{Number: number, Platform: words[1], LoadSectors: sectors})
		case "El Torito img path":
			number, name, _ := strings.Cut(strings.TrimSpace(value), " ")
			for i := range im.Boot {
				if strconv.FormatInt(im.Boot[i].Number, 10) == number {
					im.Boot[i].Path = strings.TrimSpace(name)
				}
			}
		}
	}
	return nil
}

func (im *Image) tree(entries, times, extents []string) error {
	for _, line := range entries {
		name, node, ok := parseRow(line)
		if !ok {
			return broken("unknown line of a listing")
		}
		im.Names = append(im.Names, name)
		im.Nodes[name] = node
	}
	for _, line := range times {
		name, when, ok := parseTime(line)
		node, known := im.Nodes[name]
		if !ok || !known {
			return broken("unknown line of a list of times")
		}
		node.Modified = when
		im.Nodes[name] = node
	}
	for _, line := range extents {
		if strings.HasPrefix(line, "Report layout:") {
			continue
		}
		name, part, ok := parseExtent(line)
		node, known := im.Nodes[name]
		if !ok || !known {
			return broken("unknown line of a list of extents")
		}
		node.extents = append(node.extents, part)
		im.Nodes[name] = node
	}
	return nil
}

const zisofsMagic = "\x37\xe4\x53\x96\xc9\xdb\xd6\x07"

// content hashes each file from its blocks, without xorriso, so it can tell when a copy differs.
func (im *Image) content(ctx context.Context, path, subject string) error {
	f, err := os.Open(path)
	if err != nil {
		return fileError(err, subject, "")
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err == nil {
		im.Bytes = info.Size()
	}
	for name, node := range im.Nodes {
		if node.Type != typeFile {
			continue
		}
		start := make([]byte, len(zisofsMagic))
		if n, _ := io.ReadFull(node.reader(f), start); n == len(start) && string(start) == zisofsMagic {
			node.packed = true
		}
		var size int64
		node.sum, size, err = hash(contextReader{ctx, node.reader(f)})
		if err != nil {
			return fileError(err, subject, "")
		}
		if size != node.Size && !node.packed {
			return refuse(InvalidImage, subject)
		}
		im.Nodes[name] = node
	}
	return nil
}

// reader gives the content of a file from the blocks of its image.
func (n Node) reader(f io.ReaderAt) io.Reader {
	parts := make([]io.Reader, len(n.extents))
	for i, part := range n.extents {
		parts[i] = io.NewSectionReader(f, part.start*blockSize, part.blocks*blockSize)
	}
	return io.LimitReader(io.MultiReader(parts...), n.Size)
}

// contextReader stops a long read at a signal.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := stopped(c.ctx); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func hash(r io.Reader) (sum [sha256.Size]byte, size int64, err error) {
	h := sha256.New()
	size, err = io.Copy(h, r)
	h.Sum(sum[:0])
	return sum, size, err
}
