package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	refLengthInd = regexp.MustCompile(`/Length\s+(\d+)\s+(\d+)\s+R`)
	refLengthDir = regexp.MustCompile(`/Length\s+(\d+)(?:\s|/|>|$)`)
	streamLine   = regexp.MustCompile(`(?m)(?:^stream|endstream)[ \t\r]*$`)
	filterFlate  = regexp.MustCompile(`/Filter\s*/FlateDecode(?:\s|/|>|$)`)
	refObjStmN   = regexp.MustCompile(`/N\s+(\d+)`)
	refObjStmFst = regexp.MustCompile(`/First\s+(\d+)`)
)

// maxInflated bounds what one file may inflate into memory, in its object streams and its
// cross-reference stream together. A small file can declare a huge one.
const maxInflated = 64 << 20

// file holds the bytes of a PDF, and what its cross-reference says about them.
type file struct {
	data []byte
	// objs gives the offset of each object, and ends the offset where the next one starts.
	objs map[objKey]int
	ends map[int]int
	// compressed holds the objects of the object streams.
	compressed map[int][]byte
	// left is what the file may still inflate into memory.
	left int
}

// bound ends each object where the next one starts, so no byte belongs to two objects.
func (f *file) bound(stop int) error {
	offsets := slices.Sorted(maps.Values(f.objs))
	f.ends = make(map[int]int, len(offsets))
	for i, off := range offsets {
		end := stop
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		if off >= end {
			return fmt.Errorf("PDF objects overlap at offset %d", off)
		}
		f.ends[off] = end
	}
	return nil
}

// object returns the body of an object. A stream or a title may hold the text endobj, so the last one counts.
func (f *file) object(key objKey, off int) ([]byte, error) {
	prefix := fmt.Sprintf("%d %d obj", key.num, key.gen)
	chunk := f.data[off:f.ends[off]]
	if !bytes.HasPrefix(chunk, []byte(prefix)) {
		return nil, fmt.Errorf("PDF object %d %d missing header", key.num, key.gen)
	}
	afterHdr := chunk[len(prefix):]
	endIdx := bytes.LastIndex(afterHdr, []byte("endobj"))
	if endIdx < 0 {
		return nil, fmt.Errorf("PDF object %d %d missing endobj", key.num, key.gen)
	}
	body := afterHdr[:endIdx]
	// Qt can put the opening bracket of a reference array immediately after obj.
	if len(body) == 0 || (!bytes.ContainsAny(body[:1], " \n\r\t<") && !kidsArray.Match(body)) {
		return nil, fmt.Errorf("PDF object %d %d malformed delimiter", key.num, key.gen)
	}
	return body, nil
}

func findStreamStart(body []byte) (int, int, bool) {
	search := body
	base := 0
	for {
		idx := bytes.Index(search, []byte("stream"))
		if idx < 0 {
			return 0, 0, false
		}
		pos := base + idx
		after := body[pos+len("stream"):]
		eol := 0
		if bytes.HasPrefix(after, []byte("\r\n")) {
			eol = 2
		} else if bytes.HasPrefix(after, []byte("\n")) {
			eol = 1
		}
		if eol > 0 && bytes.HasSuffix(bytes.TrimRight(body[:pos], " \t\r\n"), []byte(">>")) {
			return pos, pos + len("stream") + eol, true
		}
		base = pos + len("stream")
		search = body[base:]
	}
}

type stmEntry struct {
	num  int
	body []byte
}

func (f *file) objectStream(body []byte) ([]stmEntry, error) {
	dictEnd, payloadStart, hasStream := findStreamStart(body)
	if !hasStream {
		return nil, fmt.Errorf("PDF ObjStm missing stream")
	}
	afterStream := body[payloadStart:]
	endStream := bytes.LastIndex(afterStream, []byte("endstream"))
	if endStream < 0 {
		return nil, fmt.Errorf("PDF ObjStm missing endstream")
	}
	dict := string(body[:dictEnd])
	raw := afterStream[:endStream]
	wantLen, err := f.length(dict)
	if err != nil {
		return nil, err
	}
	if !streamLengthMatches(raw, wantLen) {
		return nil, fmt.Errorf("PDF ObjStm length mismatch")
	}
	payload := raw[:wantLen]
	if filterFlate.MatchString(dict) {
		decoded, err := f.inflate(payload)
		if err != nil {
			return nil, fmt.Errorf("PDF ObjStm flate invalid: %w", err)
		}
		payload = decoded
	}
	nm := refObjStmN.FindStringSubmatch(dict)
	fm := refObjStmFst.FindStringSubmatch(dict)
	if len(nm) != 2 || len(fm) != 2 {
		return nil, fmt.Errorf("PDF ObjStm missing /N or /First")
	}
	nObjs, errN := strconv.Atoi(nm[1])
	first, errF := strconv.Atoi(fm[1])
	if errN != nil || errF != nil || nObjs < 0 || first < 0 || first > len(payload) {
		return nil, fmt.Errorf("PDF ObjStm invalid /N or /First")
	}
	fields := strings.Fields(string(payload[:first]))
	if nObjs > len(fields)/2 {
		return nil, fmt.Errorf("PDF ObjStm header truncated")
	}
	nums := make([]int, nObjs)
	offs := make([]int, nObjs)
	maxOff := len(payload) - first
	for i := range nObjs {
		num, e1 := strconv.Atoi(fields[i*2])
		off, e2 := strconv.Atoi(fields[i*2+1])
		if e1 != nil || e2 != nil || num <= 0 || off < 0 || off > maxOff {
			return nil, fmt.Errorf("PDF ObjStm entry %d invalid", i)
		}
		nums[i], offs[i] = num, off
	}
	out := make([]stmEntry, nObjs)
	for i := range nObjs {
		start := first + offs[i]
		end := len(payload)
		if i+1 < nObjs {
			end = first + offs[i+1]
		}
		if end < start {
			return nil, fmt.Errorf("PDF ObjStm offsets out of order")
		}
		out[i] = stmEntry{num: nums[i], body: payload[start:end]}
	}
	return out, nil
}

// inflate returns the bytes of a Flate stream, and takes them from what the file may still inflate.
func (f *file) inflate(payload []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	decoded, err := io.ReadAll(io.LimitReader(zr, int64(f.left)+1))
	if err == nil && len(decoded) > f.left {
		err = fmt.Errorf("the file inflates more than %d bytes of objects", maxInflated)
	}
	f.left -= len(decoded)
	return decoded, errors.Join(err, zr.Close())
}

func (f *file) verifyStream(key objKey, body []byte) error {
	dictEnd, payloadStart, hasStream := findStreamStart(body)
	if !hasStream {
		// Damage to one keyword, or to the dictionary before it, hides the stream.
		if streamLine.Match(body) {
			return fmt.Errorf("PDF object %d holds a damaged stream", key.num)
		}
		return nil
	}
	afterStream := body[payloadStart:]
	endStream := bytes.LastIndex(afterStream, []byte("endstream"))
	if endStream < 0 {
		return fmt.Errorf("PDF object %d missing endstream", key.num)
	}
	raw := afterStream[:endStream]
	dict := string(body[:dictEnd])
	declaredLen, err := f.length(dict)
	if err != nil {
		return err
	}
	if !streamLengthMatches(raw, declaredLen) {
		return fmt.Errorf("PDF object %d stream length %d does not match /Length %d", key.num, len(raw), declaredLen)
	}
	payload := raw[:declaredLen]
	// Decode parameters change what the inflated bytes mean, not whether they inflate.
	if filterFlate.MatchString(dict) {
		zr, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("PDF object %d flate stream invalid: %w", key.num, err)
		}
		_, readErr := io.Copy(io.Discard, zr)
		_ = zr.Close()
		if readErr != nil {
			return fmt.Errorf("PDF object %d flate stream truncated: %w", key.num, readErr)
		}
	}
	return nil
}

func (f *file) length(dict string) (int, error) {
	if ind, err := parseRef(refLengthInd, dict, "/Length"); err == nil {
		var lenBody []byte
		if off, ok := f.objs[ind]; ok {
			b, err := f.object(ind, off)
			if err != nil {
				return 0, err
			}
			lenBody = b
		} else if ind.gen == 0 {
			b, ok := f.compressed[ind.num]
			if !ok {
				return 0, fmt.Errorf("PDF indirect /Length %d not found", ind.num)
			}
			lenBody = b
		} else {
			return 0, fmt.Errorf("PDF indirect /Length %d %d not found", ind.num, ind.gen)
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(lenBody)))
		if err != nil || n < 0 {
			return 0, fmt.Errorf("PDF indirect /Length %d invalid", ind.num)
		}
		return n, nil
	}
	if m := refLengthDir.FindStringSubmatch(dict); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 0 {
			return 0, fmt.Errorf("PDF direct /Length invalid")
		}
		return n, nil
	}
	return 0, fmt.Errorf("PDF stream missing /Length")
}

func streamLengthMatches(raw []byte, want int) bool {
	if want < 0 || want > len(raw) {
		return false
	}
	trail := raw[want:]
	return len(trail) == 0 || bytes.Equal(trail, []byte("\n")) || bytes.Equal(trail, []byte("\r\n")) || bytes.Equal(trail, []byte("\r"))
}
