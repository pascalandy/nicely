package client

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// cutQuote describes a CSV file that ends inside a quoted text. qsv closes the text itself, and exits 0.
const cutQuote = "the last quoted text never ends, so the file looks cut"

// notCSV lists the first words of the calls whose input has another format, or counts as bytes.
var notCSV = []string{"blake3", "excel", "geoconvert", "json", "jsonl", "readstat", "snappy"}

// checkWhole refuses an input that qsv reads without an error although its end is missing.
func (j *job) checkWhole(private, path string) error {
	word := strings.Fields(j.op.Call)[0]
	switch strings.ToLower(filepath.Ext(path)) {
	case ".avro":
		if word == "sqlp" {
			// qsv sqlp reads the bytes of an Avro file as CSV.
			return &UsageError{Hint: "avro", Detail: path}
		}
	case ".sz":
		if word == "blake3" || word == "snappy" || j.op.Kind == Mime {
			return nil
		}
		if _, err := j.exec(j.program([]string{"snappy", "validate", "--quiet", "--", private})); err != nil {
			return err
		}
		return j.refuseCut(private, path)
	case ".dta":
		return wholeStata(private)
	case "", ".csv", ".tsv", ".tab", ".ssv", ".txt":
		// A geoconvert can read CSV too.
		csv := !slices.Contains(notCSV, word) || j.req.Args["from"] == "csv"
		if !csv || j.op.Kind == Mime {
			return nil
		}
		return j.refuseCut(private, path)
	}
	return nil
}

func (j *job) refuseCut(private, path string) error {
	if j.op.Kind == WellFormed {
		return nil
	}
	open, err := j.cut(private, path)
	if err == nil && open {
		err = &InvalidInputError{Detail: cutQuote}
	}
	return err
}

// cut reports a CSV file that ends inside a quoted text. It reads the content of a snappy file.
func (j *job) cut(private, path string) (bool, error) {
	if ext := filepath.Ext(path); strings.EqualFold(ext, ".sz") {
		path = strings.TrimSuffix(path, ext)
		packed := private
		private = j.ws.path("tmp", "plain.csv")
		if err := os.Remove(private); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, &RuntimeError{Detail: err.Error()}
		}
		if _, err := j.exec(j.program([]string{"snappy", "decompress", "--quiet", "--output=" + private, "--", packed})); err != nil {
			return false, err
		}
	}
	return openQuote(private, delimiter(path))
}

// openQuote reports a file that ends inside a quoted text. A quote opens a text only at the start of a field.
func openQuote(path string, comma rune) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	if mark, _ := r.Peek(3); string(mark) == "\xef\xbb\xbf" {
		_, _ = r.Discard(3)
	}
	inside, start := false, true
	for {
		c, err := r.ReadByte()
		if errors.Is(err, io.EOF) {
			return inside, nil
		}
		if err != nil {
			return false, &RuntimeError{Detail: err.Error()}
		}
		switch {
		case inside && c == '"':
			if next, _ := r.Peek(1); len(next) == 1 && next[0] == '"' {
				_, _ = r.Discard(1)
				continue
			}
			inside = false
		case inside:
		case c == '"' && start:
			inside, start = true, false
		default:
			start = rune(c) == comma || c == '\n' || c == '\r'
		}
	}
}

// wholeStata checks the last mark of a Stata file since version 117. qsv reads the rows of a file without it.
func wholeStata(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
	if strings.HasPrefix(string(data), "<stata_dta>") && !strings.HasSuffix(string(data), "</stata_dta>") {
		return &InvalidInputError{Detail: "the Stata file has no end"}
	}
	return nil
}

// luauEffects names the functions of a script that write a file, start a program, or change the environment, which holds
// the dead proxy. It also names those that can reach them under another name (sources/qsv-failures.txt).
var luauEffects = regexp.MustCompile(`\b(?:qsv_writefile|qsv_writejson|qsv_cmd|qsv_shellcmd|qsv_setenv|getfenv|loadstring|require)\b`)

// copyStatement finds the one SQL statement of qsv that writes a file. A text such as 'copy to' counts too.
var copyStatement = regexp.MustCompile(`(?is)\bcopy\b.*\bto\b`)

// checkEffects refuses a script or a query that changes files outside the output of the call, also in a dry run.
func (j *job) checkEffects() error {
	switch strings.Fields(j.op.Call)[0] {
	case "luau":
		for _, name := range []string{"script", "begin"} {
			text, err := source(j.req.Args[name], "file:", ".lua", ".luau")
			if err != nil {
				return err
			}
			if found := luauEffects.FindString(text); found != "" {
				return &UsageError{Hint: "luau_effects", Detail: found}
			}
		}
	case "sqlp":
		text, err := source(j.req.Args["sql"], "", ".sql")
		if err != nil {
			return err
		}
		if copyStatement.MatchString(text) {
			return &UsageError{Hint: "sql_copy", Detail: "COPY"}
		}
	}
	return nil
}

// source returns the text of a script, which qsv takes from the word itself or from the file that it names.
func source(word, prefix string, extensions ...string) (string, error) {
	path, named := word, false
	if prefix != "" {
		path, named = strings.CutPrefix(word, prefix)
	}
	if !named && !slices.Contains(extensions, strings.ToLower(filepath.Ext(word))) {
		return word, nil
	}
	if err := checkInput(path); err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", &RuntimeError{Detail: err.Error()}
	}
	return string(data), nil
}
