package client

import (
	"archive/zip"
	"bytes"
	"io"
	"path"
)

// textCells counts the cells that a workbook stores as text. An xlsx file marks them t="s", and an ODS file marks them string.
func textCells(file string) (int, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return 0, malformed("workbook")
	}
	defer func() { _ = z.Close() }()
	count := 0
	for _, f := range z.File {
		if path.Dir(f.Name) != "xl/worksheets" && f.Name != "content.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return 0, malformed("workbook")
		}
		data, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return 0, malformed("workbook")
		}
		for _, mark := range []string{` t="s"`, ` t="inlineStr"`, `office:value-type="string"`} {
			count += bytes.Count(data, []byte(mark))
		}
	}
	return count, nil
}
