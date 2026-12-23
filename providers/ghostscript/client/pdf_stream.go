package client

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var (
	pdfRefLengthInd = regexp.MustCompile(`/Length\s+(\d+)\s+(\d+)\s+R`)
	pdfRefLengthDir = regexp.MustCompile(`/Length\s+(\d+)(?:\s|/|>|$)`)
	pdfFilterFlate  = regexp.MustCompile(`/Filter\s*/FlateDecode(?:\s|/|>|$)`)
	pdfRefObjStmN   = regexp.MustCompile(`/N\s+(\d+)`)
	pdfRefObjStmFst = regexp.MustCompile(`/First\s+(\d+)`)
)

func readPDFObjectBody(data []byte, stop int, key pdfObjKey, off int) ([]byte, error) {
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

func findPDFStreamStart(body []byte) (int, int, bool) {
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

type pdfStmEntry struct {
	num  int
	body []byte
}

func extractObjStmObjects(data []byte, stop int, objs map[pdfObjKey]int, body []byte) ([]pdfStmEntry, error) {
	dictEnd, payloadStart, hasStream := findPDFStreamStart(body)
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
	wantLen, err := resolvePDFLength(data, stop, objs, nil, dict)
	if err != nil {
		return nil, err
	}
	if !streamLengthMatches(raw, wantLen) {
		return nil, fmt.Errorf("PDF ObjStm length mismatch")
	}
	payload := raw[:wantLen]
	if pdfFilterFlate.MatchString(dict) {
		zr, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("PDF ObjStm flate invalid: %w", err)
		}
		decoded, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			return nil, fmt.Errorf("PDF ObjStm flate truncated: %w", err)
		}
		payload = decoded
	}
	nm := pdfRefObjStmN.FindStringSubmatch(dict)
	fm := pdfRefObjStmFst.FindStringSubmatch(dict)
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
	out := make([]pdfStmEntry, nObjs)
	for i := range nObjs {
		start := first + offs[i]
		end := len(payload)
		if i+1 < nObjs {
			end = first + offs[i+1]
		}
		if end < start {
			return nil, fmt.Errorf("PDF ObjStm offsets out of order")
		}
		out[i] = pdfStmEntry{num: nums[i], body: payload[start:end]}
	}
	return out, nil
}

func verifyPDFObjectStream(data []byte, stop int, objs map[pdfObjKey]int, compressed map[int][]byte, key pdfObjKey, body []byte) error {
	dictEnd, payloadStart, hasStream := findPDFStreamStart(body)
	if !hasStream {
		return nil
	}
	afterStream := body[payloadStart:]
	endStream := bytes.LastIndex(afterStream, []byte("endstream"))
	if endStream < 0 {
		return fmt.Errorf("PDF object %d missing endstream", key.num)
	}
	raw := afterStream[:endStream]
	dict := string(body[:dictEnd])
	declaredLen, err := resolvePDFLength(data, stop, objs, compressed, dict)
	if err != nil {
		return err
	}
	if !streamLengthMatches(raw, declaredLen) {
		return fmt.Errorf("PDF object %d stream length %d does not match /Length %d", key.num, len(raw), declaredLen)
	}
	payload := raw[:declaredLen]
	if pdfFilterFlate.MatchString(dict) && !strings.Contains(dict, "/DecodeParms") {
		zr, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("PDF object %d flate stream invalid: %w", key.num, err)
		}
		_, readErr := io.ReadAll(zr)
		_ = zr.Close()
		if readErr != nil {
			return fmt.Errorf("PDF object %d flate stream truncated: %w", key.num, readErr)
		}
	}
	return nil
}

func resolvePDFLength(data []byte, stop int, objs map[pdfObjKey]int, compressed map[int][]byte, dict string) (int, error) {
	if ind, err := parsePDFRef(pdfRefLengthInd, dict, "/Length"); err == nil {
		var lenBody []byte
		if off, ok := objs[ind]; ok {
			b, err := readPDFObjectBody(data, stop, ind, off)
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
	if m := pdfRefLengthDir.FindStringSubmatch(dict); len(m) == 2 {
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
