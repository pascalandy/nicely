package client

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"slices"
)

// The elements that the walk of a Matroska file needs, by their IDs in the Matroska specification.
const (
	idHeader      = 0x1A45DFA3
	idDocType     = 0x4282
	idSegment     = 0x18538067
	idCluster     = 0x1F43B675
	idChapters    = 0x1043A770
	idEdition     = 0x45B9
	idAtom        = 0xB6
	idStart       = 0x91
	idVoid        = 0xEC
	idBlockGroup  = 0xA0
	idBlock       = 0xA1
	idSimpleBlock = 0xA3
)

// matroska describes the structure of a Matroska or WebM file.
type matroska struct {
	docType  string
	clusters int
	// frames and content count the frames of each track number, and their bytes as stored.
	frames, content map[uint64]int64
	// chapters holds the element of the chapters, with their names and languages.
	chapters []byte
}

// errCut reports a file that ends inside an element, or whose elements do not fill it.
var errCut = errors.New("the file ends too early or is damaged")

// walker reads elements one after the other. It enters a segment, a cluster, and a block group, and passes over the rest.
type walker struct {
	r    *bufio.Reader
	file *os.File
	pos  int64
}

// vint reads a number of variable length. With marked, it keeps the length marker, as an ID does.
func (w *walker) vint(marked bool) (value uint64, unknown bool, err error) {
	first, err := w.r.ReadByte()
	if err != nil {
		return 0, false, err
	}
	w.pos++
	length, mask := 1, byte(0x80)
	for ; mask != 0 && first&mask == 0; mask >>= 1 {
		length++
	}
	if mask == 0 || marked && length > 4 {
		return 0, false, errCut
	}
	value = uint64(first)
	if !marked {
		value &^= uint64(mask)
	}
	ones := first|^(mask-1) == 0xff
	for range length - 1 {
		b, err := w.r.ReadByte()
		if err != nil {
			return 0, false, errCut
		}
		w.pos++
		value, ones = value<<8|uint64(b), ones && b == 0xff
	}
	return value, ones && !marked, nil
}

func (w *walker) skip(n int64) error {
	w.pos += n
	if w.file != nil && n > int64(w.r.Buffered()) {
		if _, err := w.file.Seek(w.pos, io.SeekStart); err != nil {
			return err
		}
		w.r.Reset(w.file)
		return nil
	}
	if _, err := io.CopyN(io.Discard, w.r, n); err != nil {
		return errCut
	}
	return nil
}

func (w *walker) take(n uint64) ([]byte, error) {
	if n > sidecarLimit {
		return nil, errCut
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(w.r, data); err != nil {
		return nil, errCut
	}
	w.pos += int64(n)
	return data, nil
}

// walk reads a file of at most size bytes, whose last segment ends with it. It counts each frame.
// Each element has to end inside the cluster, the block group, or the segment that holds it.
func (w *walker) walk(size int64) (matroska, error) {
	m := matroska{frames: map[uint64]int64{}, content: map[uint64]int64{}}
	// Each end is -1 while no element of that kind with a known size is open.
	segments, segment, cluster, group := 0, int64(-1), int64(-1), int64(-1)
	// An open element with an unknown size has no end, so these tell where the walk stands.
	inSegment, inCluster, filled := false, false, false
	for {
		if group == w.pos {
			group = -1
		}
		if cluster == w.pos {
			cluster, inCluster = -1, false
		}
		if segment == w.pos {
			segment, inSegment, inCluster = -1, false, false
		}
		id, _, err := w.vint(true)
		if errors.Is(err, io.EOF) && segments > 0 && segment < 0 && cluster < 0 && group < 0 {
			return m, nil
		}
		if err != nil {
			return m, errCut
		}
		length, unknown, err := w.vint(false)
		if err != nil || m.docType == "" && id != idHeader {
			return m, errCut
		}
		limit := size
		for _, end := range []int64{segment, cluster, group} {
			if end >= 0 {
				limit = end
			}
		}
		next := w.pos + int64(length)
		if unknown {
			next = -1
		} else if next > limit {
			return m, errCut
		}
		top := id == idHeader || id == idSegment
		framed := id == idBlockGroup || id == idSimpleBlock
		if top && segment >= 0 || !top && !inSegment && id != idVoid || framed && (!inCluster || group >= 0) || id == idBlock && (group < 0 || filled) {
			return m, errCut
		}
		switch {
		case id == idHeader && !unknown:
			head, err := w.take(length)
			if err != nil {
				return m, err
			}
			m.docType = docType(head)
		case id == idSegment:
			segments++
			segment, inSegment, inCluster = next, true, false
		case id == idCluster && cluster < 0 && group < 0:
			m.clusters++
			cluster, inCluster = next, true
		case unknown || id == idCluster:
			return m, errCut
		case id == idChapters:
			m.chapters, err = w.take(length)
		case id == idBlockGroup:
			group, filled = next, false
		case id == idBlock || id == idSimpleBlock:
			// A block group holds one block.
			filled = id == idBlock
			err = w.block(int64(length), &m)
		default:
			err = w.skip(int64(length))
		}
		if err != nil {
			return m, err
		}
	}
}

// block counts the frames of one block, which lacing can group.
func (w *walker) block(length int64, m *matroska) error {
	end := w.pos + length
	track, _, err := w.vint(false)
	if err != nil {
		return errCut
	}
	head, err := w.take(3)
	if err != nil {
		return err
	}
	frames := int64(1)
	if head[2]&0x06 != 0 {
		count, err := w.take(1)
		if err != nil {
			return err
		}
		frames += int64(count[0])
	}
	if end < w.pos {
		return errCut
	}
	m.frames[track] += frames
	m.content[track] += end - w.pos
	return w.skip(end - w.pos)
}

// children gives the content of each element with an ID, in the content of the one that holds them.
func children(data []byte, wanted uint64) (found [][]byte) {
	w := &walker{r: bufio.NewReader(bytes.NewReader(data))}
	for {
		id, _, err := w.vint(true)
		if err != nil {
			return found
		}
		length, _, err := w.vint(false)
		if err != nil {
			return found
		}
		content, err := w.take(length)
		if err != nil {
			return found
		}
		if id == wanted {
			found = append(found, content)
		}
	}
}

// docType finds the document type in the content of the first element.
func docType(head []byte) string {
	for _, text := range children(head, idDocType) {
		return string(bytes.TrimRight(text, "\x00"))
	}
	return ""
}

// chapterStarts gives the start of each top chapter of each edition in nanoseconds, from first to last.
func chapterStarts(chapters []byte) []int64 {
	var starts []int64
	for _, edition := range children(chapters, idEdition) {
		for _, atom := range children(edition, idAtom) {
			start := int64(0)
			for _, number := range children(atom, idStart) {
				for _, b := range number {
					start = start<<8 | int64(b)
				}
			}
			starts = append(starts, start)
		}
	}
	slices.Sort(starts)
	return starts
}

// readMatroska counts the frames of a whole file, and reads each byte.
func readMatroska(r io.Reader) (matroska, error) {
	w := &walker{r: bufio.NewReaderSize(r, 1<<20)}
	return w.walk(math.MaxInt64)
}

// scanMatroska checks that the elements of a file fill it. It passes over the content of each frame.
func scanMatroska(f *os.File, size int64) (matroska, error) {
	w := &walker{r: bufio.NewReader(f), file: f}
	return w.walk(size)
}
