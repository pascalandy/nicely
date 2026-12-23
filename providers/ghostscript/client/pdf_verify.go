package client

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	pdfTypeCatalog = regexp.MustCompile(`/Type\s*/Catalog(?:\s|/|<|>|\[|\]|$)`)
	pdfTypePages   = regexp.MustCompile(`/Type\s*/Pages(?:\s|/|<|>|\[|\]|$)`)
	pdfTypePage    = regexp.MustCompile(`/Type\s*/Page(?:\s|/|<|>|\[|\]|$)`)
	pdfTypeObjStm  = regexp.MustCompile(`/Type\s*/ObjStm(?:\s|/|<|>|\[|\]|$)`)
	pdfMediaBox    = regexp.MustCompile(`/MediaBox\s*\[\s*([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s*\]`)
	pdfRefSize     = regexp.MustCompile(`/Size\s+(\d+)`)
	pdfRefRoot     = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	pdfRefPages    = regexp.MustCompile(`/Pages\s+(\d+)\s+(\d+)\s+R`)
	pdfRefCount    = regexp.MustCompile(`/Count\s+(\d+)`)
	pdfRefKids     = regexp.MustCompile(`/Kids\s*\[([^\]]+)\]`)
	pdfRefContents = regexp.MustCompile(`/Contents\s+(\d+)\s+(\d+)\s+R`)
	pdfRefAny      = regexp.MustCompile(`(\d+)\s+(\d+)\s+R`)
)

type pdfObjKey struct{ num, gen int }

// verifyPDF validates classic xref tables or PDF 1.5+ XRef streams and the reachable page tree.
func verifyPDF(data []byte) error {
	trimmed := bytes.TrimRight(data, " \r\n\t")
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(trimmed, []byte("%%EOF")) {
		return fmt.Errorf("PDF lacks header or EOF trailer")
	}
	sxIdx := bytes.LastIndex(trimmed, []byte("startxref"))
	if sxIdx < 0 {
		return fmt.Errorf("PDF lacks startxref offset")
	}
	after := strings.TrimSpace(string(trimmed[sxIdx+len("startxref") : len(trimmed)-len("%%EOF")]))
	xrefOff, err := strconv.Atoi(after)
	if err != nil || xrefOff <= 0 || xrefOff >= sxIdx {
		return fmt.Errorf("PDF startxref offset is out of bounds")
	}
	var (
		objs     map[pdfObjKey]int
		objStms  map[int]bool
		rootKey  pdfObjKey
		bodyStop = xrefOff
	)
	if bytes.HasPrefix(data[xrefOff:], []byte("xref")) {
		objs, rootKey, err = parseClassicXref(data, xrefOff, sxIdx)
		if err != nil {
			return err
		}
	} else {
		objs, objStms, rootKey, err = parseXRefStream(data, xrefOff, sxIdx)
		if err != nil {
			return err
		}
		bodyStop = sxIdx
	}
	for key, off := range objs {
		if _, err := readPDFObjectBody(data, bodyStop, key, off); err != nil {
			return err
		}
	}
	for stmNum := range objStms {
		stmKey := pdfObjKey{num: stmNum, gen: 0}
		off, ok := objs[stmKey]
		if !ok {
			return fmt.Errorf("PDF object stream %d missing from xref", stmNum)
		}
		body, err := readPDFObjectBody(data, bodyStop, stmKey, off)
		if err != nil || !pdfTypeObjStm.Match(body) {
			return fmt.Errorf("PDF object %d is not a valid ObjStm", stmNum)
		}
	}
	return verifyPDFPageTree(data, bodyStop, objs, rootKey)
}

func checkPDFSize(dict string, totalEntries int) error {
	m := pdfRefSize.FindStringSubmatch(dict)
	if len(m) != 2 {
		return fmt.Errorf("PDF trailer missing /Size")
	}
	declared, err := strconv.Atoi(m[1])
	if err != nil || declared < 1 || declared != totalEntries {
		return fmt.Errorf("PDF trailer /Size does not match xref count")
	}
	return nil
}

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
	body := afterHdr[:endIdx]
	if sIdx := bytes.Index(body, []byte("stream\n")); sIdx >= 0 && !bytes.Contains(body[sIdx+7:], []byte("endstream")) {
		return nil, fmt.Errorf("PDF object %d %d truncated stream", key.num, key.gen)
	}
	return body, nil
}

func parsePDFRef(re *regexp.Regexp, src, label string) (pdfObjKey, error) {
	m := re.FindStringSubmatch(src)
	if len(m) != 3 {
		return pdfObjKey{}, fmt.Errorf("PDF missing %s reference", label)
	}
	num, err1 := strconv.Atoi(m[1])
	gen, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return pdfObjKey{}, fmt.Errorf("PDF invalid %s reference", label)
	}
	return pdfObjKey{num: num, gen: gen}, nil
}

func hasValidMediaBox(objStr string) bool {
	m := pdfMediaBox.FindStringSubmatch(objStr)
	if len(m) != 5 {
		return false
	}
	x0, e0 := strconv.ParseFloat(m[1], 64)
	y0, e1 := strconv.ParseFloat(m[2], 64)
	x1, e2 := strconv.ParseFloat(m[3], 64)
	y1, e3 := strconv.ParseFloat(m[4], 64)
	return e0 == nil && e1 == nil && e2 == nil && e3 == nil && x1 > x0 && y1 > y0
}

func verifyPDFPageTree(data []byte, stop int, objs map[pdfObjKey]int, rootKey pdfObjKey) error {
	rootOff, ok := objs[rootKey]
	if !ok {
		return fmt.Errorf("PDF /Root missing from xref")
	}
	rootBody, err := readPDFObjectBody(data, stop, rootKey, rootOff)
	if err != nil {
		return err
	}
	rootStr := string(rootBody)
	if !pdfTypeCatalog.MatchString(rootStr) {
		return fmt.Errorf("PDF /Root missing /Type /Catalog")
	}
	pagesKey, err := parsePDFRef(pdfRefPages, rootStr, "/Pages")
	if err != nil {
		return err
	}
	visited := make(map[pdfObjKey]bool)
	leafCount, err := walkPDFPages(data, stop, objs, pagesKey, false, visited)
	if err != nil {
		return err
	}
	if leafCount < 1 {
		return fmt.Errorf("PDF page tree has no pages")
	}
	return nil
}

func walkPDFPages(data []byte, stop int, objs map[pdfObjKey]int, key pdfObjKey, inheritedBox bool, visited map[pdfObjKey]bool) (int, error) {
	if visited[key] {
		return 0, fmt.Errorf("PDF page tree contains a cycle")
	}
	visited[key] = true
	off, ok := objs[key]
	if !ok {
		return 0, fmt.Errorf("PDF page-tree object %d missing from xref", key.num)
	}
	body, err := readPDFObjectBody(data, stop, key, off)
	if err != nil {
		return 0, err
	}
	s := string(body)
	hasBox := inheritedBox || hasValidMediaBox(s)
	switch {
	case pdfTypePages.MatchString(s):
		cntMatch := pdfRefCount.FindStringSubmatch(s)
		if len(cntMatch) != 2 {
			return 0, fmt.Errorf("PDF /Pages missing /Count")
		}
		declared, err := strconv.Atoi(cntMatch[1])
		if err != nil || declared < 1 {
			return 0, fmt.Errorf("PDF /Pages has invalid /Count")
		}
		kidsMatch := pdfRefKids.FindStringSubmatch(s)
		if len(kidsMatch) != 2 {
			return 0, fmt.Errorf("PDF /Pages missing /Kids")
		}
		kidRefs := pdfRefAny.FindAllStringSubmatch(kidsMatch[1], -1)
		if len(kidRefs) < 1 {
			return 0, fmt.Errorf("PDF /Pages has empty /Kids")
		}
		total := 0
		for _, ref := range kidRefs {
			num, _ := strconv.Atoi(ref[1])
			gen, _ := strconv.Atoi(ref[2])
			n, err := walkPDFPages(data, stop, objs, pdfObjKey{num: num, gen: gen}, hasBox, visited)
			if err != nil {
				return 0, err
			}
			total += n
		}
		if total != declared {
			return 0, fmt.Errorf("PDF /Pages /Count mismatch")
		}
		return total, nil
	case pdfTypePage.MatchString(s):
		if !hasBox {
			return 0, fmt.Errorf("PDF /Page missing valid /MediaBox")
		}
		if cKey, err := parsePDFRef(pdfRefContents, s, "/Contents"); err == nil {
			if _, ok := objs[cKey]; !ok {
				return 0, fmt.Errorf("PDF /Page /Contents missing from xref")
			}
		}
		return 1, nil
	default:
		return 0, fmt.Errorf("PDF page-tree object %d has unexpected /Type", key.num)
	}
}
