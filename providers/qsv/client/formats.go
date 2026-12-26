package client

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// framed reads a file that must start and end with fixed bytes.
func framed(path, start, end, what string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	if !bytes.HasPrefix(data, []byte(start)) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte(end)) {
		return nil, malformed(what)
	}
	return data, nil
}

func (j *job) geoFile(path string) (facts, error) {
	switch j.req.Args["to"] {
	case "csv":
		return j.csvFile(path, true)
	case "geojson":
		return jsonFile(path)
	case "geojsonl":
		return jsonLines(path)
	}
	return svgFile(path)
}

// svgFile reads the whole XML document. Its root is one svg element.
func svgFile(path string) (facts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	dec, root, shapes := xml.NewDecoder(bytes.NewReader(data)), "", 0
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, malformed("SVG")
		}
		if start, ok := token.(xml.StartElement); ok {
			if root == "" {
				root = start.Name.Local
			}
			shapes++
		}
	}
	if root != "svg" {
		return nil, malformed("SVG")
	}
	return facts{"elements": shapes}, nil
}

func (j *job) sqlFile(path string) (facts, error) {
	switch j.req.Args["format"] {
	case "csv":
		return j.csvFile(path, true)
	case "json":
		return jsonFile(path)
	case "jsonl":
		return jsonLines(path)
	case "parquet":
		return j.tableFile(path, "read_parquet", "Parquet")
	case "arrow":
		return j.tableFile(path, "read_ipc", "Arrow")
	}
	// qsv has no SQL function for Avro, but its count reads each block.
	end, err := j.exec(j.program([]string{"count", "--", path}))
	if err != nil {
		return nil, malformed("Avro")
	}
	rows, err := strconv.Atoi(strings.TrimSpace(string(end.Stdout)))
	if err != nil {
		return nil, malformed("Avro")
	}
	return facts{"count": rows}, nil
}

// tableFile reads each row back through a function of qsv sqlp.
func (j *job) tableFile(path, function, what string) (facts, error) {
	back := j.ws.path("tmp", "back.csv")
	query := "select * from " + function + "('" + strings.ReplaceAll(path, "'", "''") + "')"
	if _, err := j.exec(j.program([]string{"sqlp", "--quiet", "--output=" + back, "--", "SKIP_INPUT", query})); err != nil {
		return nil, malformed(what)
	}
	return j.csvFile(back, true)
}

// indexFile checks the length of an index: one 8-byte offset for each row, and the count.
func indexFile(path string) (facts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	if len(data)%8 != 0 || uint64(len(data)/8-1) != binary.BigEndian.Uint64(data[len(data)-8:]) {
		return nil, malformed("index")
	}
	return facts{"entries": len(data)/8 - 1}, nil
}

// createTable is the stored text of a table that qsv makes, such as CREATE TABLE [d] ( [id] BIGINT , [name] TEXT ).
var createTable = regexp.MustCompile(`CREATE TABLE \[[^\x00]*?\s\)`)

func sqliteFile(path string) (facts, error) {
	data, err := framed(path, "SQLite format 3\x00", "", "SQLite")
	if err != nil {
		return nil, err
	}
	if len(data) < 100 {
		return nil, malformed("SQLite")
	}
	page, pages := int(binary.BigEndian.Uint16(data[16:])), int(binary.BigEndian.Uint32(data[28:]))
	if page == 1 {
		page = 65536
	}
	if page*pages != len(data) {
		return nil, malformed("SQLite")
	}
	schema := createTable.FindAll(data, -1)
	if len(schema) == 0 {
		return nil, malformed("SQLite")
	}
	return facts{"tables": len(schema), "text_columns": bytes.Count(bytes.Join(schema, nil), []byte("] TEXT"))}, nil
}

// book is the part of the workbook metadata of qsv that the provider reads.
type book struct {
	SheetCount int `json:"sheet_count"`
	Sheet      []struct {
		Name     string `json:"name"`
		RowCount int    `json:"row_count"`
	} `json:"sheet"`
}

func (j *job) workbook(path string) (book, error) {
	var b book
	end, err := j.exec(j.program([]string{"excel", "--quiet", "--metadata=j", "--", path}))
	if err != nil {
		return b, err
	}
	err = decodeJSON(end.Stdout, &b)
	return b, err
}

func (j *job) bookFile(path string) (facts, error) {
	b, err := j.workbook(path)
	if err != nil {
		return nil, err
	}
	if b.SheetCount != len(j.inputs) || len(b.Sheet) != b.SheetCount {
		return nil, malformed("workbook")
	}
	rows, names := 0, 0
	for _, s := range b.Sheet {
		rows += max(s.RowCount-1, 0)
		names += len(s.Name)
	}
	text, err := textCells(path)
	return facts{"sheet_count": b.SheetCount, "count": rows, "names_length": names, "text_cells": text}, err
}

// checkSheet refuses an unknown sheet, because qsv reads the first sheet instead and exits 0.
func (j *job) checkSheet() error {
	want := j.req.Args["sheet"]
	if j.op.Kind != Excel || want == "" {
		return nil
	}
	b, err := j.workbook(j.req.Args["in"])
	if err != nil {
		return err
	}
	for _, s := range b.Sheet {
		if strings.EqualFold(s.Name, want) {
			return nil
		}
	}
	if n, err := strconv.Atoi(want); err == nil && n >= -b.SheetCount && n < b.SheetCount {
		return nil
	}
	return &InvalidRequestError{Detail: "the workbook has no sheet " + want}
}

// statFile converts the written file back to CSV, which reads it whole.
func (j *job) statFile(path string) (facts, error) {
	back := j.ws.path("tmp", "back.csv")
	if _, err := j.exec(j.program([]string{"readstat", "--output=" + back, "--", path})); err != nil {
		return nil, malformed("statistics file")
	}
	return j.csvFile(back, true)
}

// chartFile reads the plotly specification of each chart of the page.
func chartFile(path string) (facts, error) {
	data, err := framed(path, "<!doctype html>", "</html>", "HTML")
	if err != nil {
		return nil, err
	}
	charts, traces := 0, 0
	for rest := data; ; {
		at := bytes.Index(rest, []byte(`{"data":[`))
		if at < 0 {
			break
		}
		rest = rest[at:]
		var plot struct {
			Data   []json.RawMessage `json:"data"`
			Layout json.RawMessage   `json:"layout"`
		}
		if err := json.NewDecoder(bytes.NewReader(rest)).Decode(&plot); err == nil && plot.Layout != nil {
			charts++
			traces += len(plot.Data)
		}
		rest = rest[1:]
	}
	if charts == 0 || traces == 0 {
		return nil, malformed("chart")
	}
	return facts{"charts": charts, "traces": traces}, nil
}
