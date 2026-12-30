package client

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	opcPackageRelsNS       = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeDocRelType       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	strictOfficeDocRelType = "http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument"
	ooxmlSpreadsheetMainNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	strictSpreadsheetNS    = "http://purl.oclc.org/ooxml/spreadsheetml/main"
	ooxmlRelAttrNS         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	strictRelAttrNS        = "http://purl.oclc.org/ooxml/officeDocument/relationships"
)

type ooxmlRel struct {
	id         string
	relType    string
	target     string
	targetMode string
}

type workbookSheetRef struct {
	name  string
	relID string
}

func verifyOOXML(data []byte, expectedEntries int) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != expectedEntries {
		return fs.ErrInvalid
	}
	members := make(map[string][]byte, len(zr.File))
	seenLower := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		if !validZIPMemberName(f.Name) {
			return fs.ErrInvalid
		}
		lower := strings.ToLower(f.Name)
		if _, dup := seenLower[lower]; dup {
			return fs.ErrInvalid
		}
		plain, err := readZIPMember(f)
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext == ".xml" || ext == ".rels" {
			if err := verifyStrictXML(plain); err != nil {
				return err
			}
		}
		members[f.Name] = plain
		seenLower[lower] = f.Name
	}
	ctName, ok := seenLower["[content_types].xml"]
	if !ok || len(members[ctName]) == 0 {
		return fs.ErrInvalid
	}
	rootRelsName, ok := seenLower["_rels/.rels"]
	if !ok {
		return fs.ErrInvalid
	}
	_, rootRels, err := parseRelationships(members[rootRelsName])
	if err != nil {
		return err
	}
	wbTarget := ""
	for _, rel := range rootRels {
		if rel.relType != officeDocRelType && rel.relType != strictOfficeDocRelType {
			continue
		}
		if wbTarget != "" || !isInternalTargetMode(rel.targetMode) {
			return fs.ErrInvalid
		}
		wbTarget = rel.target
	}
	if wbTarget == "" {
		return fs.ErrInvalid
	}
	wbPath, ok := resolveOOXMLTarget("", wbTarget)
	if !ok {
		return fs.ErrInvalid
	}
	wbData, ok := members[wbPath]
	if !ok || len(wbData) == 0 {
		return fs.ErrInvalid
	}
	if strings.ToLower(filepath.Ext(wbPath)) != ".xml" {
		if err := verifyStrictXML(wbData); err != nil {
			return err
		}
	}
	wbDir := path.Dir(wbPath)
	wbRelsPath := "_rels/" + path.Base(wbPath) + ".rels"
	if wbDir != "." {
		wbRelsPath = wbDir + "/_rels/" + path.Base(wbPath) + ".rels"
	}
	wbRelsData, ok := members[wbRelsPath]
	if !ok || len(wbRelsData) == 0 {
		return fs.ErrInvalid
	}
	wbRels, _, err := parseRelationships(wbRelsData)
	if err != nil {
		return err
	}
	sheets, err := parseWorkbookSheets(wbData)
	if err != nil || len(sheets) == 0 {
		return fs.ErrInvalid
	}
	for _, sheet := range sheets {
		rel, ok := wbRels[sheet.relID]
		if !ok || !isInternalTargetMode(rel.targetMode) {
			return fs.ErrInvalid
		}
		sheetPath, ok := resolveOOXMLTarget(wbDir, rel.target)
		if !ok {
			return fs.ErrInvalid
		}
		sheetData, ok := members[sheetPath]
		if !ok || len(sheetData) == 0 {
			return fs.ErrInvalid
		}
		if strings.ToLower(filepath.Ext(sheetPath)) != ".xml" {
			if err := verifyStrictXML(sheetData); err != nil {
				return err
			}
		}
	}
	return nil
}

func validZIPMemberName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, '\\') {
		return false
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return false
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func isInternalTargetMode(mode string) bool {
	return mode == "" || strings.EqualFold(mode, "Internal")
}

func resolveOOXMLTarget(baseDir, target string) (string, bool) {
	if target == "" || strings.ContainsRune(target, '\\') {
		return "", false
	}
	var raw string
	if strings.HasPrefix(target, "/") {
		raw = strings.TrimPrefix(target, "/")
	} else if baseDir == "" || baseDir == "." {
		raw = target
	} else {
		raw = baseDir + "/" + target
	}
	var parts []string
	for _, seg := range strings.Split(raw, "/") {
		switch seg {
		case "":
			return "", false
		case ".":
			continue
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

func parseRelationships(data []byte) (map[string]ooxmlRel, []ooxmlRel, error) {
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	byID := make(map[string]ooxmlRel)
	var list []ooxmlRel
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fs.ErrInvalid
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if t.Name.Local != "Relationships" || (t.Name.Space != "" && t.Name.Space != opcPackageRelsNS) {
					return nil, nil, fs.ErrInvalid
				}
			} else if depth == 1 && t.Name.Local == "Relationship" && (t.Name.Space == "" || t.Name.Space == opcPackageRelsNS) {
				var rel ooxmlRel
				for _, a := range t.Attr {
					if a.Name.Space != "" {
						continue
					}
					switch a.Name.Local {
					case "Id":
						rel.id = a.Value
					case "Type":
						rel.relType = a.Value
					case "Target":
						rel.target = a.Value
					case "TargetMode":
						rel.targetMode = a.Value
					}
				}
				if rel.id == "" || rel.target == "" {
					return nil, nil, fs.ErrInvalid
				}
				if _, dup := byID[rel.id]; dup {
					return nil, nil, fs.ErrInvalid
				}
				byID[rel.id] = rel
				list = append(list, rel)
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return byID, list, nil
}

func parseWorkbookSheets(data []byte) ([]workbookSheetRef, error) {
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	var sheets []workbookSheetRef
	depth := 0
	inSheets := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fs.ErrInvalid
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if t.Name.Local != "workbook" || !isSpreadsheetMainSpace(t.Name.Space) {
					return nil, fs.ErrInvalid
				}
			} else if depth == 1 && t.Name.Local == "sheets" && isSpreadsheetMainSpace(t.Name.Space) {
				inSheets = true
			} else if depth == 2 && inSheets && t.Name.Local == "sheet" && isSpreadsheetMainSpace(t.Name.Space) {
				var name, relID string
				seenRelID := false
				for _, a := range t.Attr {
					switch {
					case a.Name.Local == "name" && a.Name.Space == "":
						name = a.Value
					case a.Name.Local == "id" && isSheetRelAttrSpace(a.Name.Space):
						if seenRelID {
							return nil, fs.ErrInvalid
						}
						seenRelID = true
						relID = a.Value
					}
				}
				if name == "" || relID == "" {
					return nil, fs.ErrInvalid
				}
				sheets = append(sheets, workbookSheetRef{name: name, relID: relID})
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 1 {
				inSheets = false
			}
		}
	}
	if len(sheets) == 0 {
		return nil, fs.ErrInvalid
	}
	return sheets, nil
}

func isSpreadsheetMainSpace(space string) bool {
	return space == "" || space == ooxmlSpreadsheetMainNS || space == strictSpreadsheetNS
}

func isSheetRelAttrSpace(space string) bool {
	return space == ooxmlRelAttrNS || space == strictRelAttrNS || (space != "" && !strings.Contains(space, ":"))
}

func verifyStrictXML(data []byte) error {
	if len(data) == 0 || !utf8.Valid(data) {
		return fs.ErrInvalid
	}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	depth, roots := 0, 0
	sawToken, sawDirective := false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fs.ErrInvalid
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots > 1 {
					return fs.ErrInvalid
				}
			}
			depth++
			sawToken = true
		case xml.EndElement:
			if depth <= 0 {
				return fs.ErrInvalid
			}
			depth--
			sawToken = true
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return fs.ErrInvalid
			}
			if len(t) > 0 {
				sawToken = true
			}
		case xml.Directive:
			if depth != 0 || roots != 0 || sawDirective {
				return fs.ErrInvalid
			}
			sawDirective = true
			sawToken = true
		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") {
				if t.Target != "xml" || sawToken || depth != 0 || roots != 0 {
					return fs.ErrInvalid
				}
			}
			sawToken = true
		case xml.Comment:
			sawToken = true
		default:
			return fs.ErrInvalid
		}
	}
	if roots != 1 || depth != 0 {
		return fs.ErrInvalid
	}
	return nil
}
