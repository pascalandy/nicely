package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"math/big"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/sdk/platform"
)

// maxInput bounds one input, because yq holds each document in memory.
const maxInput = 100_000_000

// fileArg keeps a path away from flags and from "-", which yq reads as stdin.
func fileArg(path string) string { return platform.FileArg(path) }

func first(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

func pathError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &FileNotFoundError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return &UsageError{Hint: "input", Detail: path}
	}
}

// readInput returns the bytes of a readable regular file of UTF-8 text.
// yq replaces invalid UTF-8 in JSON without a warning. It also reads a cut or mismatched XML file with exit 0.
// The client refuses both first (sources/yq-experiments.txt, "damaged inputs").
func readInput(path, format string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, pathError(path, err)
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxInput {
		return nil, &InvalidInputError{Path: path, Detail: "the file is larger than 100 MB"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, pathError(path, err)
	}
	if !utf8.Valid(data) {
		return nil, &InvalidInputError{Path: path, Detail: "the text is not UTF-8"}
	}
	if format == "xml" {
		if _, err := xmlRoots(data); err != nil {
			return nil, &InvalidInputError{Path: path, Detail: err.Error()}
		}
	}
	if format == "json" {
		if number := roundedNumber(data); number != "" {
			return nil, &InvalidInputError{Path: path, Detail: "yq would round the number " + number}
		}
	}
	return data, nil
}

// structured checks the names of an input. In a text with a front matter, only that part is YAML.
func structured(path string, data []byte, req Request, format string) error {
	switch format {
	case "yaml", "kyaml", "json":
		if req.front {
			offset, err := frontMatter(path, data)
			if err != nil {
				return err
			}
			data = data[:offset]
		}
		if name := repeatedKey(data); name != "" {
			return &InvalidInputError{Path: path, Detail: "a map holds the key " + name + " twice"}
		}
	case "csv", "tsv":
		return oneName(path, data, format, req.Options.CSVSeparator)
	}
	return nil
}

// repeatedKey returns the first key that one map holds twice, because yq keeps only its last value in JSON.
// JSON is read as YAML here. Text that this reader refuses gives no key, and yq then reads or refuses it.
func repeatedKey(data []byte) string {
	nodes, _ := parseYAML(data)
	for _, node := range nodes {
		if name := repeatedIn(node); name != "" {
			return name
		}
	}
	return ""
}

func repeatedIn(node *yaml.Node) string {
	seen := map[string]bool{}
	for i, child := range node.Content {
		if node.Kind == yaml.MappingNode && i%2 == 0 {
			name := child.ShortTag() + key(child)
			if seen[name] {
				return key(child)
			}
			seen[name] = true
		}
		if name := repeatedIn(child); name != "" {
			return name
		}
	}
	return ""
}

// oneName refuses a header with one name twice, because yq keeps only the last of these columns.
func oneName(path string, data []byte, format, separator string) error {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	r.LazyQuotes = true
	if format == "tsv" {
		r.Comma = '\t'
	} else if separator != "" {
		r.Comma, _ = utf8.DecodeRuneInString(separator)
	}
	header, _ := r.Read()
	for i, name := range header {
		if slices.Contains(header[:i], name) {
			return &InvalidInputError{Path: path, Detail: "two columns have the name " + name}
		}
	}
	return nil
}

// roundedNumber returns the first JSON number that a 64-bit float cannot hold, because yq rounds it with exit 0.
// Damaged JSON ends the search, and yq then refuses the file.
func roundedNumber(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	for {
		token, err := dec.Token()
		if err != nil {
			return ""
		}
		if number, ok := token.(json.Number); ok && !exact(number.String()) {
			return number.String()
		}
	}
}

func exact(number string) bool {
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return false
	}
	if value == 0 {
		mantissa, _, _ := strings.Cut(strings.ToLower(number), "e")
		return strings.Trim(mantissa, "-0.") == ""
	}
	want, ok := new(big.Rat).SetString(number)
	got, _ := new(big.Rat).SetString(strconv.FormatFloat(value, 'g', -1, 64))
	return ok && want.Cmp(got) == 0
}

// xmlRoots reads XML to its end, and counts its root elements.
func xmlRoots(data []byte) (int, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	roots, depth := 0, 0
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return roots, nil
		}
		if err != nil {
			return 0, err
		}
		switch token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
}

// frontMatter returns the offset of the closing marker of the front matter.
// Without a front matter, yq reads the whole text as YAML, so the client refuses such a file.
func frontMatter(path string, data []byte) (int, error) {
	marker := func(line []byte) bool { return string(bytes.TrimRight(line, " \t\r\n")) == "---" }
	offset := 0
	for line := range bytes.Lines(data) {
		switch {
		case offset == 0 && !marker(line):
			return 0, &InvalidInputError{Path: path, Detail: "the first line is not ---"}
		case offset > 0 && marker(line):
			return offset, nil
		case offset > 0 && bytes.HasPrefix(line, []byte("---")):
			return 0, &InvalidInputError{Path: path, Detail: "a line of the front matter starts with ---"}
		}
		offset += len(line)
	}
	return 0, &InvalidInputError{Path: path, Detail: "no --- line ends the front matter"}
}
