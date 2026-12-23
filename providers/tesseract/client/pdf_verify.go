package client

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	pdfRefSize     = regexp.MustCompile(`/Size\s+(\d+)`)
	pdfRefRoot     = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	pdfRefPages    = regexp.MustCompile(`/Pages\s+(\d+)\s+(\d+)\s+R`)
	pdfRefCount    = regexp.MustCompile(`/Count\s+(\d+)`)
	pdfRefKids     = regexp.MustCompile(`/Kids\s*\[([^\]]+)\]`)
	pdfRefContents = regexp.MustCompile(`/Contents\s+(\d+)\s+(\d+)\s+R`)
	pdfRefAny      = regexp.MustCompile(`(\d+)\s+(\d+)\s+R`)
)

type pdfObjKey struct{ num, gen int }

func verifyPDF(data []byte) error {
	trimmed := bytes.TrimRight(data, " \r\n\t")
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(trimmed, []byte("%%EOF")) {
		return &RuntimeError{Err: fmt.Errorf("truncated PDF output")}
	}
	sxIdx := bytes.LastIndex(trimmed, []byte("startxref"))
	if sxIdx < 0 {
		return &RuntimeError{Err: fmt.Errorf("missing PDF startxref")}
	}
	after := strings.TrimSpace(string(trimmed[sxIdx+len("startxref") : len(trimmed)-len("%%EOF")]))
	xrefOff, err := strconv.Atoi(after)
	if err != nil || xrefOff <= 0 || xrefOff >= sxIdx {
		return &RuntimeError{Err: fmt.Errorf("invalid PDF startxref offset")}
	}
	objs, totalEntries, trailer, err := parsePDFXrefAndTrailer(data, xrefOff, sxIdx)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	sizeMatch := pdfRefSize.FindStringSubmatch(trailer)
	if len(sizeMatch) != 2 {
		return &RuntimeError{Err: fmt.Errorf("missing PDF trailer /Size")}
	}
	declaredSize, err := strconv.Atoi(sizeMatch[1])
	if err != nil || declaredSize < 1 || declaredSize != totalEntries {
		return &RuntimeError{Err: fmt.Errorf("PDF trailer /Size %d does not match xref entries %d", declaredSize, totalEntries)}
	}
	rootKey, err := parsePDFRef(pdfRefRoot, trailer, "trailer /Root")
	if err != nil {
		return &RuntimeError{Err: err}
	}
	return verifyPDFPageTree(data, xrefOff, objs, rootKey)
}

func parsePDFXrefAndTrailer(data []byte, xrefOff, sxIdx int) (map[pdfObjKey]int, int, string, error) {
	section := string(data[xrefOff:sxIdx])
	lines := strings.Split(strings.ReplaceAll(section, "\r\n", "\n"), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "xref" {
		return nil, 0, "", fmt.Errorf("missing PDF xref table at %d", xrefOff)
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
			return nil, 0, "", fmt.Errorf("malformed PDF xref subsection header")
		}
		firstObj, err1 := strconv.Atoi(hdr[0])
		count, err2 := strconv.Atoi(hdr[1])
		if err1 != nil || err2 != nil || firstObj < 0 || count <= 0 || i+count >= len(lines) {
			return nil, 0, "", fmt.Errorf("incomplete PDF xref subsection")
		}
		i++
		for j := range count {
			fields := strings.Fields(lines[i+j])
			if len(fields) != 3 || (fields[2] != "n" && fields[2] != "f") {
				return nil, 0, "", fmt.Errorf("malformed PDF xref entry %d", firstObj+j)
			}
			off, errA := strconv.Atoi(fields[0])
			gen, errB := strconv.Atoi(fields[1])
			if errA != nil || errB != nil || off < 0 || gen < 0 {
				return nil, 0, "", fmt.Errorf("invalid PDF xref offset/gen for object %d", firstObj+j)
			}
			if fields[2] == "n" {
				if off <= 0 || off >= xrefOff {
					return nil, 0, "", fmt.Errorf("PDF object %d offset %d out of bounds", firstObj+j, off)
				}
				objs[pdfObjKey{num: firstObj + j, gen: gen}] = off
			}
			totalEntries++
		}
		i += count
	}
	if i >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "trailer") {
		return nil, 0, "", fmt.Errorf("missing PDF trailer after xref")
	}
	trailer := strings.Join(lines[i:], "\n")
	if !strings.Contains(trailer, "<<") || !strings.Contains(trailer, ">>") {
		return nil, 0, "", fmt.Errorf("malformed PDF trailer dictionary")
	}
	for key, off := range objs {
		if _, err := readPDFObjectBody(data, xrefOff, key, off); err != nil {
			return nil, 0, "", err
		}
	}
	return objs, totalEntries, trailer, nil
}

func readPDFObjectBody(data []byte, xrefOff int, key pdfObjKey, off int) ([]byte, error) {
	prefix := fmt.Sprintf("%d %d obj", key.num, key.gen)
	chunk := data[off:xrefOff]
	if !bytes.HasPrefix(chunk, []byte(prefix)) {
		return nil, fmt.Errorf("PDF object %d %d missing header at offset %d", key.num, key.gen, off)
	}
	afterHdr := chunk[len(prefix):]
	if len(afterHdr) == 0 || (afterHdr[0] != '\n' && afterHdr[0] != '\r' && afterHdr[0] != ' ' && afterHdr[0] != '\t' && afterHdr[0] != '<') {
		return nil, fmt.Errorf("PDF object %d %d malformed delimiter", key.num, key.gen)
	}
	endIdx := bytes.Index(afterHdr, []byte("endobj"))
	if endIdx < 0 {
		return nil, fmt.Errorf("PDF object %d %d missing endobj", key.num, key.gen)
	}
	body := afterHdr[:endIdx]
	if sIdx := bytes.Index(body, []byte("stream\n")); sIdx >= 0 {
		if !bytes.Contains(body[sIdx+7:], []byte("endstream")) {
			return nil, fmt.Errorf("PDF object %d %d truncated stream", key.num, key.gen)
		}
	}
	return body, nil
}

func parsePDFRef(re *regexp.Regexp, src, label string) (pdfObjKey, error) {
	m := re.FindStringSubmatch(src)
	if len(m) != 3 {
		return pdfObjKey{}, fmt.Errorf("missing PDF %s reference", label)
	}
	num, err1 := strconv.Atoi(m[1])
	gen, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return pdfObjKey{}, fmt.Errorf("invalid PDF %s reference", label)
	}
	return pdfObjKey{num: num, gen: gen}, nil
}

func verifyPDFPageTree(data []byte, xrefOff int, objs map[pdfObjKey]int, rootKey pdfObjKey) error {
	rootOff, ok := objs[rootKey]
	if !ok {
		return &RuntimeError{Err: fmt.Errorf("PDF /Root object not in xref")}
	}
	rootBody, err := readPDFObjectBody(data, xrefOff, rootKey, rootOff)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	rootStr := string(rootBody)
	if !strings.Contains(rootStr, "/Type /Catalog") {
		return &RuntimeError{Err: fmt.Errorf("PDF /Root missing /Type /Catalog")}
	}
	pagesKey, err := parsePDFRef(pdfRefPages, rootStr, "/Pages")
	if err != nil {
		return &RuntimeError{Err: err}
	}
	pagesOff, ok := objs[pagesKey]
	if !ok {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages object not in xref")}
	}
	pagesBody, err := readPDFObjectBody(data, xrefOff, pagesKey, pagesOff)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	pagesStr := string(pagesBody)
	if !strings.Contains(pagesStr, "/Type /Pages") {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages missing /Type /Pages")}
	}
	cntMatch := pdfRefCount.FindStringSubmatch(pagesStr)
	if len(cntMatch) != 2 {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages missing /Count")}
	}
	pageCount, err := strconv.Atoi(cntMatch[1])
	if err != nil || pageCount < 1 {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages has zero pages")}
	}
	kidsMatch := pdfRefKids.FindStringSubmatch(pagesStr)
	if len(kidsMatch) != 2 {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages missing /Kids")}
	}
	kidRefs := pdfRefAny.FindAllStringSubmatch(kidsMatch[1], -1)
	if len(kidRefs) < 1 {
		return &RuntimeError{Err: fmt.Errorf("PDF /Pages /Kids is empty")}
	}
	for _, ref := range kidRefs {
		num, _ := strconv.Atoi(ref[1])
		gen, _ := strconv.Atoi(ref[2])
		pageKey := pdfObjKey{num: num, gen: gen}
		pageOff, exists := objs[pageKey]
		if !exists {
			return &RuntimeError{Err: fmt.Errorf("PDF page object %d not in xref", num)}
		}
		pageBody, err := readPDFObjectBody(data, xrefOff, pageKey, pageOff)
		if err != nil {
			return &RuntimeError{Err: err}
		}
		pageStr := string(pageBody)
		if !strings.Contains(pageStr, "/Type /Page") {
			return &RuntimeError{Err: fmt.Errorf("PDF kid %d missing /Type /Page", num)}
		}
		if cKey, err := parsePDFRef(pdfRefContents, pageStr, "/Contents"); err == nil {
			if _, ok := objs[cKey]; !ok {
				return &RuntimeError{Err: fmt.Errorf("PDF page /Contents object missing from xref")}
			}
		}
	}
	return nil
}
