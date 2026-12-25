package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var (
	refLengthInd = regexp.MustCompile(`/Length\s+(\d+)\s+(\d+)\s+R`)
	refLengthDir = regexp.MustCompile(`/Length\s+(\d+)(?:\s|/|>|$)`)
	filterFlate  = regexp.MustCompile(`/Filter\s*/FlateDecode(?:\s|/|>|$)`)
	refObjStmN   = regexp.MustCompile(`/N\s+(\d+)`)
	refObjStmFst = regexp.MustCompile(`/First\s+(\d+)`)
)

// maxInflated bounds a stream whose bytes the check keeps: an object stream or a cross-reference stream.
const maxInflated = 256 << 20

func readObjectBody(data []byte, stop int, key objKey, off int) ([]byte, error) {
	prefix := fmt.Sprintf("%d %d obj", key.num, key.gen)
	chunk := data[off:stop]
	if !bytes.HasPrefix(chunk, []byte(prefix)) {
		return nil, fmt.Errorf("PDF object %d %d missing header", key.num, key.gen)
	}
	afterHdr := chunk[len(prefix):]
	if len(afterHdr) == 0 || (afterHdr[0] != '\n' && afterHdr[0] != '\r' && afterHdr[0] != ' ' && afterHdr[0] != '\t' && afterHdr[0] != '<') {
		return nil, fmt.Errorf("PDF object %d %d malformed delimiter", key.num, key.gen)
	}
	endIdx := bytes.Index(afterHdr, []byte("endobj"))
	if endIdx < 0 {
		return nil, fmt.Errorf("PDF object %d %d missing endobj", key.num, key.gen)
	}
	return afterHdr[:endIdx], nil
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

func extractObjStmObjects(data []byte, stop int, objs map[objKey]int, body []byte) ([]stmEntry, error) {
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
	wantLen, err := resolveLength(data, stop, objs, nil, dict)
	if err != nil {
		return nil, err
	}
	if !streamLengthMatches(raw, wantLen) {
		return nil, fmt.Errorf("PDF ObjStm length mismatch")
	}
	payload := raw[:wantLen]
	if filterFlate.MatchString(dict) {
		decoded, err := inflate(payload)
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

// inflate returns the bytes of a Flate stream, up to maxInflated: a small file can declare a huge one.
func inflate(payload []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	decoded, err := io.ReadAll(io.LimitReader(zr, maxInflated+1))
	if err == nil && len(decoded) > maxInflated {
		err = fmt.Errorf("it holds more than %d bytes", maxInflated)
	}
	return decoded, errors.Join(err, zr.Close())
}

func verifyStream(data []byte, stop int, objs map[objKey]int, compressed map[int][]byte, key objKey, body []byte) error {
	dictEnd, payloadStart, hasStream := findStreamStart(body)
	if !hasStream {
		// Damage to the keyword "stream", or to the dictionary before it, hides the stream.
		if bytes.HasSuffix(bytes.TrimSpace(body), []byte("endstream")) {
			return fmt.Errorf("PDF object %d has endstream without a stream", key.num)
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
	declaredLen, err := resolveLength(data, stop, objs, compressed, dict)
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

func resolveLength(data []byte, stop int, objs map[objKey]int, compressed map[int][]byte, dict string) (int, error) {
	if ind, err := parseRef(refLengthInd, dict, "/Length"); err == nil {
		var lenBody []byte
		if off, ok := objs[ind]; ok {
			b, err := readObjectBody(data, stop, ind, off)
			if err != nil {
				return 0, err
			}
			lenBody = b
		} else if ind.gen == 0 {
			b, ok := compressed[ind.num]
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
