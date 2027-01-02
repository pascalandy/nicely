package pdf

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	typeXRef  = regexp.MustCompile(`/Type\s*/XRef(?:\s|/|<|>|\[|\]|$)`)
	refLength = regexp.MustCompile(`/Length\s+(\d+)`)
	refW      = regexp.MustCompile(`/W\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s*\]`)
	refIndex  = regexp.MustCompile(`/Index\s*\[([^\]]+)\]`)
	objHeader = regexp.MustCompile(`^(\d+)\s+(\d+)\s+obj\b`)
)

func parseClassicXref(data []byte, xrefOff, sxIdx int) (map[objKey]int, objKey, error) {
	lines := strings.Split(strings.ReplaceAll(string(data[xrefOff:sxIdx]), "\r\n", "\n"), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "xref" {
		return nil, objKey{}, fmt.Errorf("PDF xref table missing")
	}
	objs := make(map[objKey]int)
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
			return nil, objKey{}, fmt.Errorf("malformed PDF xref subsection")
		}
		firstObj, err1 := strconv.Atoi(hdr[0])
		count, err2 := strconv.Atoi(hdr[1])
		if err1 != nil || err2 != nil || firstObj < 0 || count <= 0 || count >= len(lines)-i {
			return nil, objKey{}, fmt.Errorf("incomplete PDF xref subsection")
		}
		i++
		for j := range count {
			fields := strings.Fields(lines[i+j])
			if len(fields) != 3 || (fields[2] != "n" && fields[2] != "f") {
				return nil, objKey{}, fmt.Errorf("malformed PDF xref entry %d", firstObj+j)
			}
			off, errA := strconv.Atoi(fields[0])
			gen, errB := strconv.Atoi(fields[1])
			if errA != nil || errB != nil || off < 0 || gen < 0 {
				return nil, objKey{}, fmt.Errorf("invalid PDF xref entry %d", firstObj+j)
			}
			if fields[2] == "n" {
				if off <= 0 || off >= xrefOff {
					return nil, objKey{}, fmt.Errorf("PDF object %d offset out of bounds", firstObj+j)
				}
				objs[objKey{num: firstObj + j, gen: gen}] = off
			}
			totalEntries++
		}
		i += count
	}
	if i >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "trailer") {
		return nil, objKey{}, fmt.Errorf("PDF trailer missing")
	}
	trailer := strings.Join(lines[i:], "\n")
	dict := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(trailer), "trailer"))
	if !strings.HasPrefix(dict, "<<") || !strings.HasSuffix(dict, ">>") {
		return nil, objKey{}, fmt.Errorf("PDF trailer dictionary is malformed")
	}
	if encrypted.MatchString(dict) {
		return nil, objKey{}, fmt.Errorf("PDF encryption is unsupported")
	}
	if err := checkSize(trailer, totalEntries); err != nil {
		return nil, objKey{}, err
	}
	rootKey, err := parseRef(refRoot, trailer, "trailer /Root")
	return objs, rootKey, err
}

type compRef struct{ stmNum, idx int }

func (f *file) parseXRefStream(xrefOff, sxIdx int) (map[objKey]int, map[int]compRef, objKey, error) {
	chunk := f.data[xrefOff:sxIdx]
	hm := objHeader.FindSubmatch(chunk)
	if len(hm) != 3 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream header missing")
	}
	endObjIdx := bytes.Index(chunk, []byte("endobj"))
	if endObjIdx < 0 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream missing endobj")
	}
	objChunk := chunk[:endObjIdx]
	streamPos := bytes.Index(objChunk, []byte("stream"))
	if streamPos < 0 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef object missing stream")
	}
	dict := string(objChunk[:streamPos])
	if encrypted.MatchString(dict) {
		return nil, nil, objKey{}, fmt.Errorf("PDF encryption is unsupported")
	}
	if !typeXRef.MatchString(dict) {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream missing /Type /XRef")
	}
	sizeMatch := refSize.FindStringSubmatch(dict)
	if len(sizeMatch) != 2 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream missing /Size")
	}
	declaredSize, _ := strconv.Atoi(sizeMatch[1])
	wMatch := refW.FindStringSubmatch(dict)
	if len(wMatch) != 4 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream missing /W")
	}
	w0, _ := strconv.Atoi(wMatch[1])
	w1, _ := strconv.Atoi(wMatch[2])
	w2, _ := strconv.Atoi(wMatch[3])
	rowSize := w0 + w1 + w2
	if rowSize <= 0 || w0 > 4 || w1 > 8 || w2 > 8 {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream has invalid /W")
	}
	rawStream, err := extractPDFStreamBytes(objChunk[streamPos:], dict)
	if err != nil {
		return nil, nil, objKey{}, err
	}
	if strings.Contains(dict, "/FlateDecode") {
		decoded, err := f.inflate(rawStream)
		if err != nil {
			return nil, nil, objKey{}, fmt.Errorf("PDF XRef flate decode failed: %w", err)
		}
		rawStream = decoded
	}
	// The rows bound the declared numbers first, so no huge /Size or /Index overflows.
	if len(rawStream)%rowSize != 0 || declaredSize != len(rawStream)/rowSize {
		return nil, nil, objKey{}, fmt.Errorf("PDF XRef stream length mismatch")
	}
	ranges, err := parseXRefIndex(dict, declaredSize)
	if err != nil {
		return nil, nil, objKey{}, err
	}
	objs := make(map[objKey]int)
	objStms := make(map[int]compRef)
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
					return nil, nil, objKey{}, fmt.Errorf("PDF XRef object %d offset out of bounds", objNum)
				}
				objs[objKey{num: objNum, gen: f2}] = f1
			case 2:
				if f1 <= 0 || f2 < 0 {
					return nil, nil, objKey{}, fmt.Errorf("PDF XRef compressed entry %d invalid", objNum)
				}
				objStms[objNum] = compRef{stmNum: f1, idx: f2}
			default:
				return nil, nil, objKey{}, fmt.Errorf("PDF XRef entry %d has unknown type %d", objNum, f0)
			}
		}
	}
	rootKey, err := parseRef(refRoot, dict, "XRef /Root")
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
	if lm := refLength.FindStringSubmatch(dict); len(lm) == 2 {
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

// parseXRefIndex returns the ranges of object numbers, which must cover exactly the declared rows.
func parseXRefIndex(dict string, declaredSize int) ([][2]int, error) {
	if declaredSize < 1 {
		return nil, fmt.Errorf("PDF XRef /Size must be positive")
	}
	m := refIndex.FindStringSubmatch(dict)
	if len(m) != 2 {
		return [][2]int{{0, declaredSize}}, nil
	}
	fields := strings.Fields(m[1])
	if len(fields) == 0 || len(fields)%2 != 0 {
		return nil, fmt.Errorf("PDF XRef /Index is malformed")
	}
	ranges := make([][2]int, 0, len(fields)/2)
	left := declaredSize
	for i := 0; i < len(fields); i += 2 {
		start, err1 := strconv.Atoi(fields[i])
		cnt, err2 := strconv.Atoi(fields[i+1])
		if err1 != nil || err2 != nil || start < 0 || cnt <= 0 || cnt > left {
			return nil, fmt.Errorf("PDF XRef /Index range invalid")
		}
		ranges = append(ranges, [2]int{start, cnt})
		left -= cnt
	}
	if left != 0 {
		return nil, fmt.Errorf("PDF XRef /Index does not cover /Size")
	}
	return ranges, nil
}

func readBigUint(b []byte) int {
	v := 0
	for _, c := range b {
		v = (v << 8) | int(c)
	}
	return v
}
