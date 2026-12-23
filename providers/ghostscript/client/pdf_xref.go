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
	pdfTypeXRef  = regexp.MustCompile(`/Type\s*/XRef(?:\s|/|<|>|\[|\]|$)`)
	pdfRefLength = regexp.MustCompile(`/Length\s+(\d+)`)
	pdfRefW      = regexp.MustCompile(`/W\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s*\]`)
	pdfRefIndex  = regexp.MustCompile(`/Index\s*\[([^\]]+)\]`)
	pdfObjHeader = regexp.MustCompile(`^(\d+)\s+(\d+)\s+obj\b`)
)

func parseClassicXref(data []byte, xrefOff, sxIdx int) (map[pdfObjKey]int, pdfObjKey, error) {
	lines := strings.Split(strings.ReplaceAll(string(data[xrefOff:sxIdx]), "\r\n", "\n"), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "xref" {
		return nil, pdfObjKey{}, fmt.Errorf("PDF xref table missing")
	}
	objs := make(map[pdfObjKey]int)
	totalEntries := 0
	i := 1
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			i++
			continue
		}
		if strings.HasPrefix(line, "trailer") {
			break
		}
		hdr := strings.Fields(line)
		if len(hdr) != 2 {
			return nil, pdfObjKey{}, fmt.Errorf("malformed PDF xref subsection")
		}
		firstObj, err1 := strconv.Atoi(hdr[0])
		count, err2 := strconv.Atoi(hdr[1])
		if err1 != nil || err2 != nil || firstObj < 0 || count <= 0 || i+count >= len(lines) {
			return nil, pdfObjKey{}, fmt.Errorf("incomplete PDF xref subsection")
		}
		i++
		for j := range count {
			fields := strings.Fields(lines[i+j])
			if len(fields) != 3 || (fields[2] != "n" && fields[2] != "f") {
				return nil, pdfObjKey{}, fmt.Errorf("malformed PDF xref entry %d", firstObj+j)
			}
			off, errA := strconv.Atoi(fields[0])
			gen, errB := strconv.Atoi(fields[1])
			if errA != nil || errB != nil || off < 0 || gen < 0 {
				return nil, pdfObjKey{}, fmt.Errorf("invalid PDF xref entry %d", firstObj+j)
			}
			if fields[2] == "n" {
				if off <= 0 || off >= xrefOff {
					return nil, pdfObjKey{}, fmt.Errorf("PDF object %d offset out of bounds", firstObj+j)
				}
				objs[pdfObjKey{num: firstObj + j, gen: gen}] = off
			}
			totalEntries++
		}
		i += count
	}
	if i >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "trailer") {
		return nil, pdfObjKey{}, fmt.Errorf("PDF trailer missing")
	}
	trailer := strings.Join(lines[i:], "\n")
	if err := checkPDFSize(trailer, totalEntries); err != nil {
		return nil, pdfObjKey{}, err
	}
	rootKey, err := parsePDFRef(pdfRefRoot, trailer, "trailer /Root")
	return objs, rootKey, err
}

type pdfCompRef struct{ stmNum, idx int }

func parseXRefStream(data []byte, xrefOff, sxIdx int) (map[pdfObjKey]int, map[int]pdfCompRef, pdfObjKey, error) {
	chunk := data[xrefOff:sxIdx]
	hm := pdfObjHeader.FindSubmatch(chunk)
	if len(hm) != 3 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream header missing")
	}
	endObjIdx := bytes.Index(chunk, []byte("endobj"))
	if endObjIdx < 0 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream missing endobj")
	}
	objChunk := chunk[:endObjIdx]
	streamPos := bytes.Index(objChunk, []byte("stream"))
	if streamPos < 0 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef object missing stream")
	}
	dict := string(objChunk[:streamPos])
	if !pdfTypeXRef.MatchString(dict) {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream missing /Type /XRef")
	}
	sizeMatch := pdfRefSize.FindStringSubmatch(dict)
	if len(sizeMatch) != 2 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream missing /Size")
	}
	declaredSize, _ := strconv.Atoi(sizeMatch[1])
	wMatch := pdfRefW.FindStringSubmatch(dict)
	if len(wMatch) != 4 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream missing /W")
	}
	w0, _ := strconv.Atoi(wMatch[1])
	w1, _ := strconv.Atoi(wMatch[2])
	w2, _ := strconv.Atoi(wMatch[3])
	rowSize := w0 + w1 + w2
	if rowSize <= 0 || w0 > 4 || w1 > 8 || w2 > 8 {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream has invalid /W")
	}
	rawStream, err := extractPDFStreamBytes(objChunk[streamPos:], dict)
	if err != nil {
		return nil, nil, pdfObjKey{}, err
	}
	if strings.Contains(dict, "/FlateDecode") {
		zr, err := zlib.NewReader(bytes.NewReader(rawStream))
		if err != nil {
			return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef flate decode failed: %w", err)
		}
		decoded, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef flate read failed: %w", err)
		}
		rawStream = decoded
	}
	ranges, totalEntries, err := parseXRefIndex(dict, declaredSize)
	if err != nil {
		return nil, nil, pdfObjKey{}, err
	}
	if totalEntries != declaredSize || len(rawStream) != totalEntries*rowSize {
		return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef stream length mismatch")
	}
	objs := make(map[pdfObjKey]int)
	objStms := make(map[int]pdfCompRef)
	pos := 0
	for _, rg := range ranges {
		for j := range rg[1] {
			objNum := rg[0] + j
			f0 := readBigUint(rawStream[pos : pos+w0])
			if w0 == 0 {
				f0 = 1
			}
			f1 := readBigUint(rawStream[pos+w0 : pos+w0+w1])
			f2 := readBigUint(rawStream[pos+w0+w1 : pos+rowSize])
			pos += rowSize
			switch f0 {
			case 0:
			case 1:
				if f1 <= 0 || f1 >= sxIdx {
					return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef object %d offset out of bounds", objNum)
				}
				objs[pdfObjKey{num: objNum, gen: f2}] = f1
			case 2:
				if f1 <= 0 || f2 < 0 {
					return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef compressed entry %d invalid", objNum)
				}
				objStms[objNum] = pdfCompRef{stmNum: f1, idx: f2}
			default:
				return nil, nil, pdfObjKey{}, fmt.Errorf("PDF XRef entry %d has unknown type %d", objNum, f0)
			}
		}
	}
	rootKey, err := parsePDFRef(pdfRefRoot, dict, "XRef /Root")
	return objs, objStms, rootKey, err
}

func extractPDFStreamBytes(afterStream []byte, dict string) ([]byte, error) {
	body := afterStream[len("stream"):]
	switch {
	case bytes.HasPrefix(body, []byte("\r\n")):
		body = body[2:]
	case bytes.HasPrefix(body, []byte("\n")):
		body = body[1:]
	default:
		return nil, fmt.Errorf("PDF XRef stream missing line break")
	}
	endIdx := bytes.Index(body, []byte("endstream"))
	if endIdx < 0 {
		return nil, fmt.Errorf("PDF XRef stream missing endstream")
	}
	payload := body[:endIdx]
	if lm := pdfRefLength.FindStringSubmatch(dict); len(lm) == 2 {
		wantLen, _ := strconv.Atoi(lm[1])
		if wantLen < 0 || wantLen > len(payload) {
			return nil, fmt.Errorf("PDF XRef stream shorter than /Length")
		}
		payload = payload[:wantLen]
	} else {
		payload = bytes.TrimRight(payload, "\r\n")
	}
	return payload, nil
}

func parseXRefIndex(dict string, declaredSize int) ([][2]int, int, error) {
	if declaredSize < 1 {
		return nil, 0, fmt.Errorf("PDF XRef /Size must be positive")
	}
	m := pdfRefIndex.FindStringSubmatch(dict)
	if len(m) != 2 {
		return [][2]int{{0, declaredSize}}, declaredSize, nil
	}
	fields := strings.Fields(m[1])
	if len(fields) == 0 || len(fields)%2 != 0 {
		return nil, 0, fmt.Errorf("PDF XRef /Index is malformed")
	}
	ranges := make([][2]int, 0, len(fields)/2)
	total := 0
	for i := 0; i < len(fields); i += 2 {
		start, err1 := strconv.Atoi(fields[i])
		cnt, err2 := strconv.Atoi(fields[i+1])
		if err1 != nil || err2 != nil || start < 0 || cnt <= 0 {
			return nil, 0, fmt.Errorf("PDF XRef /Index range invalid")
		}
		ranges = append(ranges, [2]int{start, cnt})
		total += cnt
	}
	return ranges, total, nil
}

func readBigUint(b []byte) int {
	v := 0
	for _, c := range b {
		v = (v << 8) | int(c)
	}
	return v
}
