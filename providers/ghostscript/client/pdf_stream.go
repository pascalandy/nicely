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

func verifyPDFObjectStream(data []byte, stop int, objs map[pdfObjKey]int, key pdfObjKey, body []byte) error {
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
	declaredLen, hasLen, err := resolvePDFLength(data, stop, objs, dict)
	if err != nil {
		return err
	}
	payload := bytes.TrimRight(raw, "\r\n")
	if hasLen {
		if !streamLengthMatches(raw, declaredLen) {
			return fmt.Errorf("PDF object %d stream length %d does not match /Length %d", key.num, len(raw), declaredLen)
		}
		payload = raw[:declaredLen]
	}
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

func resolvePDFLength(data []byte, stop int, objs map[pdfObjKey]int, dict string) (int, bool, error) {
	if ind, err := parsePDFRef(pdfRefLengthInd, dict, "/Length"); err == nil {
		off, ok := objs[ind]
		if !ok {
			return 0, false, nil
		}
		lenBody, err := readPDFObjectBody(data, stop, ind, off)
		if err != nil {
			return 0, false, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(lenBody)))
		if err != nil || n < 0 {
			return 0, false, fmt.Errorf("PDF indirect /Length %d invalid", ind.num)
		}
		return n, true, nil
	}
	if m := pdfRefLengthDir.FindStringSubmatch(dict); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 0 {
			return 0, false, fmt.Errorf("PDF direct /Length invalid")
		}
		return n, true, nil
	}
	return 0, false, fmt.Errorf("PDF stream missing /Length")
}

func streamLengthMatches(raw []byte, want int) bool {
	if want < 0 || want > len(raw) {
		return false
	}
	trail := raw[want:]
	return len(trail) == 0 || bytes.Equal(trail, []byte("\n")) || bytes.Equal(trail, []byte("\r\n")) || bytes.Equal(trail, []byte("\r"))
}
