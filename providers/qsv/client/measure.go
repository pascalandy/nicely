package client

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type facts = map[string]any

// measure reads a private result whole in its format, and returns the numbers that describe it.
func (j *job) measure(path string) (facts, error) {
	switch j.op.Kind {
	case CSV, Excel:
		return j.csvFile(path, true)
	case Headless:
		return j.csvFile(path, false)
	case Lines:
		return lineFile(path, true)
	case Text:
		return lineFile(path, false)
	case JSON:
		return jsonFile(path)
	case JSONL:
		return jsonLines(path)
	case Synth:
		if j.req.Flags["format"] == "jsonl" {
			return jsonLines(path)
		}
		return j.csvFile(path, true)
	case Geo:
		return j.geoFile(path)
	case SQL:
		return j.sqlFile(path)
	case Index:
		return indexFile(path)
	case Parquet:
		return j.parquetFile(path)
	case XLSX, ODS:
		return j.bookFile(path)
	case SQLite:
		return sqliteFile(path)
	case Stat:
		return j.statFile(path)
	case Snappy:
		_, err := j.exec(j.program([]string{"snappy", "validate", "--quiet", "--", path}))
		return facts{}, err
	case Any:
		return facts{}, nil
	case Chart:
		return chartFile(path)
	case Hash:
		return j.hashes(path)
	}
	return nil, &RuntimeError{Detail: "no check for " + string(j.op.Kind)}
}

func malformed(what string) error { return &RuntimeError{Detail: "qsv wrote malformed " + what} }

func delimiter(path string) rune {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsv", ".tab":
		return '\t'
	case ".ssv":
		return ';'
	}
	return ','
}

// csvFile counts the rows below the header. A result that qsv cut short has no final line break.
func (j *job) csvFile(path string, header bool) (facts, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	tail := &tailReader{r: f}
	r := csv.NewReader(bufio.NewReader(tail))
	r.Comma, r.FieldsPerRecord, r.ReuseRecord = delimiter(path), -1, true
	// The caller asked for text that breaks the quoting rules.
	r.LazyQuotes = j.req.Flags["quote-style"] == "never"
	rows, columns := 0, 0
	for ; ; rows++ {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, malformed("CSV")
		}
		if rows == 0 {
			columns = len(record)
		}
	}
	if tail.last != '\n' {
		return nil, malformed("CSV")
	}
	if header && rows > 0 && (!j.req.on("no-headers") || strings.HasPrefix(j.op.Call, "rename")) {
		rows--
	}
	return facts{"count": rows, "column_count": columns}, nil
}

// sameRows compares the rows of a result with those of its input, for an operation that must keep them all.
func (j *job) sameRows(found facts) error {
	if !j.op.Keep || j.req.on("no-headers") {
		return nil
	}
	end, err := j.exec(j.program([]string{"count", "--flexible", "--", j.req.Args["in"]}))
	if err != nil {
		return err
	}
	want, err := strconv.Atoi(strings.TrimSpace(string(end.Stdout)))
	if err != nil {
		return &RuntimeError{Detail: "qsv count gave no number"}
	}
	if found["count"] != want {
		return &RuntimeError{Detail: "the result has another number of rows than the input"}
	}
	return nil
}

func lineFile(path string, whole bool) (facts, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	lines := 0
	for {
		line, err := r.ReadSlice('\n')
		if err == nil {
			lines++
			continue
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if !errors.Is(err, io.EOF) {
			return nil, &RuntimeError{Detail: err.Error()}
		}
		if len(line) > 0 {
			if whole {
				return nil, malformed("text")
			}
			lines++
		}
		return facts{"lines": lines}, nil
	}
}

// jsonFile counts all values of one JSON document.
func jsonFile(path string) (facts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	if !json.Valid(data) {
		return nil, malformed("JSON")
	}
	values, text := countValues(data)
	found := facts{"values": values, "text_length": text}
	var items []json.RawMessage
	if json.Unmarshal(data, &items) == nil {
		found["count"] = len(items)
	}
	return found, nil
}

// countValues counts the values and object keys, and the bytes of their texts.
func countValues(data []byte) (count, text int) {
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		token, err := dec.Token()
		if err != nil {
			return count, text
		}
		if s, ok := token.(string); ok {
			text += len(s)
		}
		if d, ok := token.(json.Delim); !ok || d == '{' || d == '[' {
			count++
		}
	}
}

func jsonLines(path string) (facts, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	tail := &tailReader{r: f}
	dec := json.NewDecoder(tail)
	count, text := 0, 0
	for {
		var row map[string]any
		err := dec.Decode(&row)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, malformed("JSON lines")
		}
		count++
		for _, value := range row {
			if s, ok := value.(string); ok {
				text += len(s)
			}
		}
	}
	if tail.last != '\n' {
		return nil, malformed("JSON lines")
	}
	return facts{"count": count, "text_length": text}, nil
}

// tailReader keeps the last byte that it read.
type tailReader struct {
	r    io.Reader
	last byte
}

func (t *tailReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if n > 0 {
		t.last = p[n-1]
	}
	return n, err
}
