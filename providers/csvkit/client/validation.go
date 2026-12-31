package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	CodeInput          contract.Code = "CSVKIT_INPUT"
	CodeRegex          contract.Code = "CSVKIT_REGEX"
	CodeKey            contract.Code = "CSVKIT_KEY"
	CodeSQL            contract.Code = "CSVKIT_SQL"
	CodeJSON           contract.Code = "CSVKIT_JSON"
	CodeWorkbook       contract.Code = "CSVKIT_WORKBOOK"
	CodeSheet          contract.Code = "CSVKIT_SHEET"
	CodeEncoding       contract.Code = "CSVKIT_ENCODING"
	CodeRows           contract.Code = "CSVKIT_ROWS"
	CodeEmpty          contract.Code = "CSVKIT_EMPTY"
	CodeColumns        contract.Code = "CSVKIT_COLUMNS"
	CodeDatabase       contract.Code = "CSVKIT_DATABASE"
	CodeOutputConflict contract.Code = "CSVKIT_OUTPUT_CONFLICT"
	CodeLimit          contract.Code = "CSVKIT_LIMIT"
)

// stderr signatures and their triggering commands are in sources/errors.txt.
var (
	sqlPaths      = []string{"csvkit query", "csvkit export", "csvkit schema", "csvkit dialect", "csvkit create", "csvkit insert"}
	jsonPaths     = []string{"csvkit convert", "csvkit ndjson", "csvkit from-geojson", "csvkit from-key"}
	workbookPaths = []string{"csvkit convert", "csvkit sheets", "csvkit sheet", "csvkit workbook"}
	sheetPaths    = []string{"csvkit sheet", "csvkit sheets", "csvkit workbook"}
	stderrRules   = []struct {
		pattern string
		code    contract.Code
		paths   []string
	}{
		{"ColumnIdentifierError:", CodeInput, nil},
		{"need to escape, but no escapechar set", CodeInput, nil},
		{"must exist in the schema file", CodeInput, []string{"csvkit fixed"}},
		{"Error reading schema at line ", CodeInput, []string{"csvkit fixed"}},
		{"PatternError:", CodeRegex, []string{"csvkit regex"}},
		{"is not unique in the key column", CodeKey, []string{"csvkit keyed"}},
		{"no such table:", CodeSQL, sqlPaths},
		{"no such column:", CodeSQL, sqlPaths},
		{"syntax error", CodeSQL, sqlPaths},
		{"JSONDecodeError:", CodeJSON, jsonPaths},
		{"BadZipFile:", CodeWorkbook, workbookPaths},
		{"Worksheet ", CodeSheet, sheetPaths},
		{"KeyError:", CodeInput, nil},
		{"Your file is not \"utf-8-sig\" encoded", CodeEncoding, nil},
	}
)

func failure(call provider.Call, code contract.Code) *contract.Outcome {
	if code == CodeInput {
		return invalid(call)
	}
	suffix := strings.ToLower(strings.TrimPrefix(string(code), "CSVKIT_"))
	out := provider.Fail(call, code, "csvkit.failed", "csvkit.hint."+suffix, nil)
	return &out
}

func validDialect(v string) bool {
	switch v {
	case "sqlite", "mysql", "postgresql", "oracle", "mssql":
		return true
	default:
		return false
	}
}

func validGroups(v string) bool {
	parts := strings.Split(v, ",")
	return len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && strings.TrimSpace(parts[1]) != ""
}

func parseFixedSchema(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(b) {
		return 0, false
	}
	rd := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
	header, err := rd.Read()
	if err != nil {
		return 0, false
	}
	colIdx, startIdx, lenIdx := -1, -1, -1
	for i, col := range header {
		switch col {
		case "column":
			if colIdx >= 0 {
				return 0, false
			}
			colIdx = i
		case "start":
			if startIdx >= 0 {
				return 0, false
			}
			startIdx = i
		case "length":
			if lenIdx >= 0 {
				return 0, false
			}
			lenIdx = i
		}
	}
	if colIdx < 0 || startIdx < 0 || lenIdx < 0 {
		return 0, false
	}
	seenCols := map[string]bool{}
	rows, maxEnd := 0, 0
	oneBased := false
	for {
		row, err := rd.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, false
		}
		name := strings.TrimSpace(row[colIdx])
		if name == "" || seenCols[name] {
			return 0, false
		}
		seenCols[name] = true
		start, err := strconv.Atoi(strings.TrimSpace(row[startIdx]))
		if err != nil || start < 0 {
			return 0, false
		}
		length, err := strconv.Atoi(strings.TrimSpace(row[lenIdx]))
		if err != nil || length < 1 {
			return 0, false
		}
		if rows == 0 {
			oneBased = start == 1
		}
		offset := start
		if oneBased {
			offset = start - 1
		}
		if offset < 0 || length > math.MaxInt-offset {
			return 0, false
		}
		if end := offset + length; end > maxEnd {
			maxEnd = end
		}
		rows++
	}
	return maxEnd, rows > 0
}

func validFixed(inputPath, schemaPath string) bool {
	maxEnd, ok := parseFixedSchema(schemaPath)
	if !ok {
		return false
	}
	b, err := os.ReadFile(inputPath)
	if err != nil || !utf8.Valid(b) {
		return false
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(b)) == 0 {
		return false
	}
	for raw := range bytes.Lines(b) {
		line := bytes.TrimSuffix(raw, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if bytes.IndexByte(line, '\r') >= 0 || utf8.RuneCount(line) < maxEnd {
			return false
		}
	}
	return true
}

func upstream(call provider.Call, stderr []byte) *contract.Outcome {
	if call.Path == "csvkit from-key" && hasLinePrefix(stderr, "KeyError:") {
		return failure(call, CodeInput)
	}
	for _, rule := range stderrRules {
		if len(rule.paths) > 0 && !slices.Contains(rule.paths, call.Path) {
			continue
		}
		if bytes.Contains(stderr, []byte(rule.pattern)) {
			return failure(call, rule.code)
		}
	}
	return Runtime(call)
}

func hasLinePrefix(data []byte, prefix string) bool {
	want := []byte(prefix)
	for line := range bytes.Lines(data) {
		if bytes.HasPrefix(line, want) {
			return true
		}
	}
	return false
}

type Diagnostic struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func checking(path string) bool {
	return path == "csvkit check" || path == "csvkit length" || path == "csvkit empty"
}

func separator(path string) byte {
	if strings.EqualFold(filepath.Ext(path), ".tsv") {
		return '\t'
	}
	return ','
}

// A quote inside an unquoted field is literal. Count doubled quotes once.
func openQuote(data []byte, delimiter byte) int {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	line, start, quoted, opened := 1, true, false, 0
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if ch == '\n' {
			line++
		}
		if quoted {
			if ch == '"' {
				if i+1 < len(data) && data[i+1] == '"' {
					i++
				} else {
					quoted = false
				}
			}
			continue
		}
		if ch == '"' && start {
			quoted = true
			opened = line
		}
		start = ch == delimiter || ch == '\n' || ch == '\r'
	}
	if quoted {
		return opened
	}
	return 0
}

func (r *Request) validateCSV(call provider.Call, path string) *contract.Outcome {
	b, err := os.ReadFile(path)
	if err != nil {
		return invalid(call)
	}
	if !utf8.Valid(b) {
		return failure(call, CodeEncoding)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return failure(call, CodeEmpty)
	}
	if line := openQuote(b, separator(path)); line > 0 {
		if call.Path == "csvkit check" {
			r.Diagnostics = []Diagnostic{{line, call.Printer.T("csvkit.unclosed", nil)}}
			return nil
		}
		return failure(call, CodeRows)
	}
	if r.Op.Program == "csvclean" {
		return nil
	}
	rd := csv.NewReader(bytes.NewReader(b))
	rd.Comma = rune(separator(path))
	rd.LazyQuotes = true
	count := 0
	for {
		_, err = rd.Read()
		if err == nil {
			count++
		}
		if errors.Is(err, io.EOF) && path == r.Values["input"] {
			r.Rows = count - 1
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return failure(call, CodeRows)
		}
	}
}

func parseDiagnostics(data []byte) ([]Diagnostic, bool) {
	rd := csv.NewReader(bytes.NewReader(data))
	rd.FieldsPerRecord = -1
	header, err := rd.Read()
	if err != nil || len(header) < 2 || header[0] != "line_number" || header[1] != "msg" {
		return nil, false
	}
	var result []Diagnostic
	for {
		row, err := rd.Read()
		if errors.Is(err, io.EOF) {
			return result, len(result) > 0
		}
		if err != nil || len(row) < 2 || row[1] == "" {
			return nil, false
		}
		line, err := strconv.Atoi(row[0])
		if err != nil || line < 0 {
			return nil, false
		}
		result = append(result, Diagnostic{line, row[1]})
	}
}

// Check row-preserving transformations even when truncation ends on a record boundary.
func (r Request) complete(path string, data []byte) bool {
	switch path {
	case "csvkit json", "csvkit keyed", "csvkit geojson", "csvkit stream":
		var list []json.RawMessage
		switch path {
		case "csvkit json":
			return json.Unmarshal(data, &list) == nil && len(list) == r.Rows
		case "csvkit keyed":
			var index map[string]json.RawMessage
			return json.Unmarshal(data, &index) == nil && len(index) == r.Rows
		case "csvkit geojson":
			var geo struct {
				Features []json.RawMessage `json:"features"`
			}
			return json.Unmarshal(data, &geo) == nil && len(geo.Features) == r.Rows
		default:
			return bytes.Count(bytes.TrimSpace(data), []byte("\n"))+1 == r.Rows
		}
	case "csvkit cut", "csvkit drop", "csvkit number", "csvkit format", "csvkit bom", "csvkit headerless":
		reader := csv.NewReader(bytes.NewReader(data))
		if path == "csvkit format" {
			reader.Comma = '\t'
		}
		n := 0
		for {
			_, err := reader.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return false
			}
			n++
		}
		if path != "csvkit headerless" {
			n--
		}
		return n == r.Rows
	}
	return true
}
