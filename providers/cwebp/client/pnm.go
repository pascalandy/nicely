package client

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	maxPNMLineBytes   = 1024
	maxPNMHeaderBytes = 65536
	maxPNMDimension   = 16383
	maxPNMVal         = 65535
)

var errInvalidPNM = errors.New("invalid PNM image")

func checkPNM(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	r := bufio.NewReader(io.NewSectionReader(f, 0, size))
	var pos int64
	line, err := readPNMLine(r, &pos)
	if err != nil {
		return err
	}
	magic, _, _ := strings.Cut(line, "#")
	switch strings.TrimRight(magic, " \t\r") {
	case "P5":
		return checkP5P6(r, &pos, size, 1)
	case "P6":
		return checkP5P6(r, &pos, size, 3)
	case "P7":
		return checkP7(r, &pos, size)
	default:
		return errInvalidPNM
	}
}

func checkP5P6(r *bufio.Reader, pos *int64, size, depth int64) error {
	dims, err := nextPNMFields(r, pos)
	if err != nil || len(dims) != 2 {
		return errInvalidPNM
	}
	w, okW := parsePNMInt(dims[0], 1, maxPNMDimension)
	h, okH := parsePNMInt(dims[1], 1, maxPNMDimension)
	if !okW || !okH {
		return errInvalidPNM
	}
	mv, err := nextPNMFields(r, pos)
	if err != nil || len(mv) != 1 {
		return errInvalidPNM
	}
	maxval, okM := parsePNMInt(mv[0], 1, maxPNMVal)
	if !okM {
		return errInvalidPNM
	}
	return checkPNMPayload(size-*pos, w, h, depth, maxval)
}

func checkP7(r *bufio.Reader, pos *int64, size int64) error {
	var width, height, depth, maxval, tuplDepth int
	var hasW, hasH, hasD, hasM bool
	for {
		line, err := readPNMLine(r, pos)
		if err != nil {
			return err
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "ENDHDR" {
			break
		}
		if val, ok := strings.CutPrefix(line, "TUPLTYPE "); ok {
			d := pamTupleDepth(val)
			if d == 0 || (tuplDepth != 0 && tuplDepth != d) {
				return errInvalidPNM
			}
			tuplDepth = d
			continue
		}
		if line[0] < 'A' || line[0] > 'Z' {
			return errInvalidPNM
		}
		body, _, _ := strings.Cut(line, "#")
		fields := strings.FieldsFunc(body, isPNMSpace)
		if len(fields) != 2 {
			return errInvalidPNM
		}
		switch fields[0] {
		case "WIDTH":
			n, ok := parsePNMInt(fields[1], 1, maxPNMDimension)
			if hasW || !ok {
				return errInvalidPNM
			}
			width, hasW = n, true
		case "HEIGHT":
			n, ok := parsePNMInt(fields[1], 1, maxPNMDimension)
			if hasH || !ok {
				return errInvalidPNM
			}
			height, hasH = n, true
		case "DEPTH":
			n, ok := parsePNMInt(fields[1], 1, 4)
			if hasD || !ok {
				return errInvalidPNM
			}
			depth, hasD = n, true
		case "MAXVAL":
			n, ok := parsePNMInt(fields[1], 1, maxPNMVal)
			if hasM || !ok {
				return errInvalidPNM
			}
			maxval, hasM = n, true
		default:
			return errInvalidPNM
		}
	}
	if !hasW || !hasH || !hasD || !hasM {
		return errInvalidPNM
	}
	if tuplDepth != 0 && tuplDepth != depth {
		return errInvalidPNM
	}
	return checkPNMPayload(size-*pos, width, height, int64(depth), maxval)
}

func isPNMSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\v' || r == '\f'
}

func pamTupleDepth(val string) int {
	switch val {
	case "GRAYSCALE":
		return 1
	case "GRAYSCALE_ALPHA":
		return 2
	case "RGB":
		return 3
	case "RGB_ALPHA":
		return 4
	default:
		return 0
	}
}

func nextPNMFields(r *bufio.Reader, pos *int64) ([]string, error) {
	for {
		line, err := readPNMLine(r, pos)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		body, _, _ := strings.Cut(line, "#")
		fields := strings.Fields(strings.TrimSuffix(body, "\r"))
		if len(fields) > 0 {
			return fields, nil
		}
	}
}

func readPNMLine(r *bufio.Reader, pos *int64) (string, error) {
	var buf []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			return "", errInvalidPNM
		}
		*pos++
		if *pos > maxPNMHeaderBytes {
			return "", errInvalidPNM
		}
		if b == '\n' {
			return string(buf), nil
		}
		if len(buf) >= maxPNMLineBytes {
			return "", errInvalidPNM
		}
		buf = append(buf, b)
	}
}

func parsePNMInt(s string, minVal, maxVal int) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < minVal || n > maxVal {
		return 0, false
	}
	return n, true
}

func checkPNMPayload(remaining int64, w, h int, depth int64, maxval int) error {
	if w < 1 || w > maxPNMDimension || h < 1 || h > maxPNMDimension || depth < 1 || depth > 4 || maxval < 1 || maxval > maxPNMVal {
		return errInvalidPNM
	}
	bytesPerSample := int64(1)
	if maxval > 255 {
		bytesPerSample = 2
	}
	want := int64(w) * int64(h) * depth * bytesPerSample
	if remaining != want {
		return errInvalidPNM
	}
	return nil
}
