// Package pdf verifies the structure of a PDF that a provider wrote, before
// the provider publishes it. The providers of Ghostscript and Tesseract share
// Verify, so it refuses a defect that one of them taught it for both.
//
// Verify reads the bytes alone. It runs no other tool, renders no page, and
// does not judge the text or the image of a page.
package pdf

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	typeCatalog = regexp.MustCompile(`/Type\s*/Catalog(?:\s|/|<|>|\[|\]|$)`)
	typePages   = regexp.MustCompile(`/Type\s*/Pages(?:\s|/|<|>|\[|\]|$)`)
	typePage    = regexp.MustCompile(`/Type\s*/Page(?:\s|/|<|>|\[|\]|$)`)
	typeObjStm  = regexp.MustCompile(`/Type\s*/ObjStm(?:\s|/|<|>|\[|\]|$)`)
	mediaBox    = regexp.MustCompile(`/MediaBox\s*\[\s*([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s*\]`)
	refSize     = regexp.MustCompile(`/Size\s+(\d+)`)
	refRoot     = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	refPages    = regexp.MustCompile(`/Pages\s+(\d+)\s+(\d+)\s+R`)
	refCount    = regexp.MustCompile(`/Count\s+(\d+)`)
	refKids     = regexp.MustCompile(`/Kids\s*\[([^\]]+)\]`)
	refContents = regexp.MustCompile(`/Contents\s+(\d+)\s+(\d+)\s+R`)
	refAny      = regexp.MustCompile(`(\d+)\s+(\d+)\s+R`)
)

type objKey struct{ num, gen int }

// Verify returns an error when data is no complete PDF. It checks these parts:
//
//   - the header, the end marker, and the cross-reference table or stream
//   - each object of that table, with the length of its stream
//   - the bytes of a Flate stream, without the meaning of its decode parameters
//   - the page tree, from the root to at least one page with a media box
//
// Verify knows only the shapes of PDF that Ghostscript and Tesseract write. It
// refuses a complete PDF of another shape: a catalog or pages in an object
// stream, a predictor in the cross-reference stream, encryption, and
// linearization. A rewrite by qpdf has them, so providers/qpdf does not call it.
func Verify(data []byte) error {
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
		objs     map[objKey]int
		objStms  map[int]compRef
		rootKey  objKey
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
	compressed := make(map[int][]byte)
	stmEntries := make(map[int][]stmEntry)
	for _, ref := range objStms {
		if _, done := stmEntries[ref.stmNum]; done {
			continue
		}
		stmKey := objKey{num: ref.stmNum, gen: 0}
		off, ok := objs[stmKey]
		if !ok {
			return fmt.Errorf("PDF object stream %d missing from xref", ref.stmNum)
		}
		body, err := readObjectBody(data, bodyStop, stmKey, off)
		if err != nil || !typeObjStm.Match(body) {
			return fmt.Errorf("PDF object %d is not a valid ObjStm", ref.stmNum)
		}
		entries, err := extractObjStmObjects(data, bodyStop, objs, body)
		if err != nil {
			return err
		}
		stmEntries[ref.stmNum] = entries
	}
	for objNum, ref := range objStms {
		entries := stmEntries[ref.stmNum]
		if ref.idx < 0 || ref.idx >= len(entries) || entries[ref.idx].num != objNum {
			return fmt.Errorf("PDF compressed object %d index %d mismatch in ObjStm %d", objNum, ref.idx, ref.stmNum)
		}
		compressed[objNum] = entries[ref.idx].body
	}
	for key, off := range objs {
		body, err := readObjectBody(data, bodyStop, key, off)
		if err != nil {
			return err
		}
		if err := verifyStream(data, bodyStop, objs, compressed, key, body); err != nil {
			return err
		}
	}
	return verifyPageTree(data, bodyStop, objs, rootKey)
}

func checkSize(dict string, totalEntries int) error {
	m := refSize.FindStringSubmatch(dict)
	if len(m) != 2 {
		return fmt.Errorf("PDF trailer missing /Size")
	}
	declared, err := strconv.Atoi(m[1])
	if err != nil || declared < 1 || declared != totalEntries {
		return fmt.Errorf("PDF trailer /Size does not match xref count")
	}
	return nil
}

func parseRef(re *regexp.Regexp, src, label string) (objKey, error) {
	m := re.FindStringSubmatch(src)
	if len(m) != 3 {
		return objKey{}, fmt.Errorf("PDF missing %s reference", label)
	}
	num, err1 := strconv.Atoi(m[1])
	gen, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return objKey{}, fmt.Errorf("PDF invalid %s reference", label)
	}
	return objKey{num: num, gen: gen}, nil
}

func hasValidMediaBox(objStr string) bool {
	m := mediaBox.FindStringSubmatch(objStr)
	if len(m) != 5 {
		return false
	}
	x0, e0 := strconv.ParseFloat(m[1], 64)
	y0, e1 := strconv.ParseFloat(m[2], 64)
	x1, e2 := strconv.ParseFloat(m[3], 64)
	y1, e3 := strconv.ParseFloat(m[4], 64)
	return e0 == nil && e1 == nil && e2 == nil && e3 == nil && x1 > x0 && y1 > y0
}

func verifyPageTree(data []byte, stop int, objs map[objKey]int, rootKey objKey) error {
	rootOff, ok := objs[rootKey]
	if !ok {
		return fmt.Errorf("PDF /Root missing from xref")
	}
	rootBody, err := readObjectBody(data, stop, rootKey, rootOff)
	if err != nil {
		return err
	}
	rootStr := string(rootBody)
	if !typeCatalog.MatchString(rootStr) {
		return fmt.Errorf("PDF /Root missing /Type /Catalog")
	}
	pagesKey, err := parseRef(refPages, rootStr, "/Pages")
	if err != nil {
		return err
	}
	visited := make(map[objKey]bool)
	leafCount, err := walkPages(data, stop, objs, pagesKey, false, visited)
	if err != nil {
		return err
	}
	if leafCount < 1 {
		return fmt.Errorf("PDF page tree has no pages")
	}
	return nil
}

func walkPages(data []byte, stop int, objs map[objKey]int, key objKey, inheritedBox bool, visited map[objKey]bool) (int, error) {
	if visited[key] {
		return 0, fmt.Errorf("PDF page tree contains a cycle")
	}
	visited[key] = true
	off, ok := objs[key]
	if !ok {
		return 0, fmt.Errorf("PDF page-tree object %d missing from xref", key.num)
	}
	body, err := readObjectBody(data, stop, key, off)
	if err != nil {
		return 0, err
	}
	s := string(body)
	hasBox := inheritedBox || hasValidMediaBox(s)
	switch {
	case typePages.MatchString(s):
		cntMatch := refCount.FindStringSubmatch(s)
		if len(cntMatch) != 2 {
			return 0, fmt.Errorf("PDF /Pages missing /Count")
		}
		declared, err := strconv.Atoi(cntMatch[1])
		if err != nil || declared < 1 {
			return 0, fmt.Errorf("PDF /Pages has invalid /Count")
		}
		kidsMatch := refKids.FindStringSubmatch(s)
		if len(kidsMatch) != 2 {
			return 0, fmt.Errorf("PDF /Pages missing /Kids")
		}
		kidRefs := refAny.FindAllStringSubmatch(kidsMatch[1], -1)
		if len(kidRefs) < 1 {
			return 0, fmt.Errorf("PDF /Pages has empty /Kids")
		}
		total := 0
		for _, ref := range kidRefs {
			num, _ := strconv.Atoi(ref[1])
			gen, _ := strconv.Atoi(ref[2])
			n, err := walkPages(data, stop, objs, objKey{num: num, gen: gen}, hasBox, visited)
			if err != nil {
				return 0, err
			}
			total += n
		}
		if total != declared {
			return 0, fmt.Errorf("PDF /Pages /Count mismatch")
		}
		return total, nil
	case typePage.MatchString(s):
		if !hasBox {
			return 0, fmt.Errorf("PDF /Page missing valid /MediaBox")
		}
		if cKey, err := parseRef(refContents, s, "/Contents"); err == nil {
			if _, ok := objs[cKey]; !ok {
				return 0, fmt.Errorf("PDF /Page /Contents missing from xref")
			}
		}
		return 1, nil
	default:
		return 0, fmt.Errorf("PDF page-tree object %d has unexpected /Type", key.num)
	}
}
