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
)

const (
	opcContentTypesNS          = "http://schemas.openxmlformats.org/package/2006/content-types"
	opcPackageRelsNS           = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeDocRelType           = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	strictOfficeDocRelType     = "http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument"
	worksheetRelType           = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	strictWorksheetRelType     = "http://purl.oclc.org/ooxml/officeDocument/relationships/worksheet"
	stylesRelType              = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	strictStylesRelType        = "http://purl.oclc.org/ooxml/officeDocument/relationships/styles"
	sharedStringsRelType       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"
	strictSharedStringsRelType = "http://purl.oclc.org/ooxml/officeDocument/relationships/sharedStrings"
	ooxmlSpreadsheetMainNS     = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	strictSpreadsheetNS        = "http://purl.oclc.org/ooxml/spreadsheetml/main"
	ooxmlRelAttrNS             = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	strictRelAttrNS            = "http://purl.oclc.org/ooxml/officeDocument/relationships"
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
	roots := make(map[string]xml.Name, len(zr.File))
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
			root, err := verifyStrictXML(plain)
			if err != nil {
				return err
			}
			if ext == ".rels" && (root.Local != "Relationships" || root.Space != opcPackageRelsNS) {
				return fs.ErrInvalid
			}
			roots[f.Name] = root
		}
		members[f.Name] = plain
		seenLower[lower] = f.Name
	}
	ctName, ok := seenLower["[content_types].xml"]
	if !ok || len(members[ctName]) == 0 {
		return fs.ErrInvalid
	}
	if ctRoot := roots[ctName]; ctRoot.Local != "Types" || ctRoot.Space != opcContentTypesNS {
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
	wbRoot, err := memberXMLRoot(wbPath, members, roots)
	if err != nil || wbRoot.Local != "workbook" || !isSpreadsheetMainNS(wbRoot.Space) {
		return fs.ErrInvalid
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
	wbRels, wbRelList, err := parseRelationships(wbRelsData)
	if err != nil {
		return err
	}
	sheets, err := parseWorkbookSheets(members[wbPath])
	if err != nil || len(sheets) == 0 {
		return fs.ErrInvalid
	}
	seenTargets := make(map[string]struct{}, len(sheets))
	for _, sheet := range sheets {
		rel, ok := wbRels[sheet.relID]
		if !ok || !isInternalTargetMode(rel.targetMode) || !isWorksheetRelType(rel.relType) {
			return fs.ErrInvalid
		}
		sheetPath, ok := resolveOOXMLTarget(wbDir, rel.target)
		if !ok {
			return fs.ErrInvalid
		}
		if _, dup := seenTargets[sheetPath]; dup {
			return fs.ErrInvalid
		}
		seenTargets[sheetPath] = struct{}{}
		sheetRoot, err := memberXMLRoot(sheetPath, members, roots)
		if err != nil || sheetRoot.Local != "worksheet" || !isSpreadsheetMainNS(sheetRoot.Space) {
			return fs.ErrInvalid
		}
	}
	return verifyWorkbookSupportParts(wbDir, wbRelList, members, roots)
}

func memberXMLRoot(name string, members map[string][]byte, roots map[string]xml.Name) (xml.Name, error) {
	data, ok := members[name]
	if !ok || len(data) == 0 {
		return xml.Name{}, fs.ErrInvalid
	}
	if root, ok := roots[name]; ok {
		return root, nil
	}
	root, err := verifyStrictXML(data)
	if err != nil {
		return xml.Name{}, err
	}
	roots[name] = root
	return root, nil
}

func verifyWorkbookSupportParts(wbDir string, rels []ooxmlRel, members map[string][]byte, roots map[string]xml.Name) error {
	for _, rel := range rels {
		var wantLocal string
		switch {
		case isStylesRelType(rel.relType):
			wantLocal = "styleSheet"
		case isSharedStringsRelType(rel.relType):
			wantLocal = "sst"
		default:
			continue
		}
		if !isInternalTargetMode(rel.targetMode) {
			return fs.ErrInvalid
		}
		partPath, ok := resolveOOXMLTarget(wbDir, rel.target)
		if !ok {
			return fs.ErrInvalid
		}
		partRoot, err := memberXMLRoot(partPath, members, roots)
		if err != nil || partRoot.Local != wantLocal || !isSpreadsheetMainNS(partRoot.Space) {
			return fs.ErrInvalid
		}
	}
	return nil
}

func parseRelationships(data []byte) (map[string]ooxmlRel, []ooxmlRel, error) {
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	byID := make(map[string]ooxmlRel)
	var list []ooxmlRel
	depth := 0
	sawRoot := false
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
				if t.Name.Local != "Relationships" || t.Name.Space != opcPackageRelsNS {
					return nil, nil, fs.ErrInvalid
				}
				sawRoot = true
			} else if depth == 1 && t.Name.Local == "Relationship" && t.Name.Space == opcPackageRelsNS {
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
				if rel.id == "" || rel.relType == "" || rel.target == "" {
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
	if !sawRoot {
		return nil, nil, fs.ErrInvalid
	}
	return byID, list, nil
}

func parseWorkbookSheets(data []byte) ([]workbookSheetRef, error) {
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	var sheets []workbookSheetRef
	seenNames := make(map[string]struct{})
	seenRelIDs := make(map[string]struct{})
	depth := 0
	inSheets, sawSheets := false, false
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
				if t.Name.Local != "workbook" || !isSpreadsheetMainNS(t.Name.Space) {
					return nil, fs.ErrInvalid
				}
			} else if depth == 1 && t.Name.Local == "sheets" && isSpreadsheetMainNS(t.Name.Space) {
				if sawSheets {
					return nil, fs.ErrInvalid
				}
				sawSheets = true
				inSheets = true
			} else if depth == 2 && inSheets && t.Name.Local == "sheet" && isSpreadsheetMainNS(t.Name.Space) {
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
				if _, dup := seenNames[name]; dup {
					return nil, fs.ErrInvalid
				}
				if _, dup := seenRelIDs[relID]; dup {
					return nil, fs.ErrInvalid
				}
				seenNames[name] = struct{}{}
				seenRelIDs[relID] = struct{}{}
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

func isSpreadsheetMainNS(space string) bool {
	return space == ooxmlSpreadsheetMainNS || space == strictSpreadsheetNS
}

func isSheetRelAttrSpace(space string) bool {
	return space == ooxmlRelAttrNS || space == strictRelAttrNS
}

func isWorksheetRelType(relType string) bool {
	return relType == worksheetRelType || relType == strictWorksheetRelType
}

func isStylesRelType(relType string) bool {
	return relType == stylesRelType || relType == strictStylesRelType
}

func isSharedStringsRelType(relType string) bool {
	return relType == sharedStringsRelType || relType == strictSharedStringsRelType
}
