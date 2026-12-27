package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// stderr signatures and their triggering commands are in sources/errors.txt.
var stderrRules = []struct{ pattern, code string }{
	{"ColumnIdentifierError:", "INPUT"},
	{"PatternError:", "REGEX"},
	{"is not unique in the key column", "KEY"},
	{"no such table:", "SQL"},
	{"no such column:", "SQL"},
	{"syntax error", "SQL"},
	{"JSONDecodeError:", "JSON"},
	{"BadZipFile:", "WORKBOOK"},
	{"Worksheet ", "SHEET"},
	{"Your file is not \"utf-8-sig\" encoded", "ENCODING"},
}

func failure(call provider.Call, code string) *contract.Outcome {
	if code == "INPUT" {
		return invalid(call)
	}
	out := provider.Fail(call, contract.Code("CSVKIT_"+code), "csvkit.failed", "csvkit.hint."+strings.ToLower(code), nil)
	return &out
}

func upstream(call provider.Call, stderr []byte) *contract.Outcome {
	for _, rule := range stderrRules {
		if bytes.Contains(stderr, []byte(rule.pattern)) {
			return failure(call, rule.code)
		}
	}
	return Runtime(call)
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
		return failure(call, "ENCODING")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return failure(call, "EMPTY")
	}
	if line := openQuote(b, separator(path)); line > 0 {
		if call.Path == "csvkit check" {
			r.Diagnostics = []Diagnostic{{line, call.Printer.T("csvkit.unclosed", nil)}}
			return nil
		}
		return failure(call, "ROWS")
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
			return failure(call, "ROWS")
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
