package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

// importLimit bounds the table that one import reads.
const importLimit = 64_000_000

func importInvalid(path string) error {
	return &Error{Code: CodeImportInvalid, Reason: "import_invalid", Value: path}
}

// Import writes the tags of one row of a JSON or CSV table. The row names the input
// in SourceFile, or "*" for any file.
func (c Client) Import(ctx context.Context, call provider.Call, input, table, format string, t Target) (Written, error) {
	if err := checkInput(table); err != nil {
		return Written{}, err
	}
	if info, err := os.Stat(table); err != nil || info.Size() > importLimit {
		return Written{}, importInvalid(table)
	}
	data, err := os.ReadFile(table)
	if err != nil {
		return Written{}, mapInput(table, err)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	option, pick := "-json=", pickJSON
	switch format {
	case "json":
	case "csv":
		option, pick = "-csv=", pickCSV
	default:
		return Written{}, usage("format", format)
	}
	row, err := pick(table, input, data)
	if err != nil {
		return Written{}, err
	}
	return c.write(ctx, call, job{input: input, also: []string{table}, verbose: true, args: func(s scratch) ([]string, error) {
		path := filepath.Join(s.dir, "table")
		if os.WriteFile(path, row, 0o600) != nil {
			return nil, runtimeError(table)
		}
		return []string{"-v1", option + path}, nil
	}}, t)
}

// importable drops FileName and Directory, as ExifTool does, and refuses the other
// names that would reach the file system.
func importable(name string) (bool, error) {
	if slices.Contains([]string{"SourceFile", "FileName", "Directory", "System:FileName", "System:Directory"}, name) {
		return false, nil
	}
	// An export holds the facts of the old file, which no write can set.
	for _, group := range []string{"System:", "File:", "ExifTool:", "Composite:"} {
		if len(name) > len(group) && name[:len(group)] == group {
			return false, nil
		}
	}
	err := checkWriteTag(name)
	return err == nil, err
}

func pickJSON(table, input string, data []byte) ([]byte, error) {
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, importInvalid(table)
	}
	picked := map[string]json.RawMessage{}
	// The row of the file comes after the default row, so it wins.
	for _, want := range []string{"*", input} {
		for _, row := range rows {
			source := "*"
			if raw, ok := row["SourceFile"]; ok && json.Unmarshal(raw, &source) != nil {
				return nil, importInvalid(table)
			}
			if source != want {
				continue
			}
			for name, value := range row {
				ok, err := importable(name)
				if err != nil {
					return nil, err
				}
				if ok {
					picked[name] = value
				}
			}
		}
	}
	if len(picked) == 0 {
		return nil, importInvalid(table)
	}
	picked["SourceFile"] = json.RawMessage(`"*"`)
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode([]map[string]json.RawMessage{picked}) != nil {
		return nil, importInvalid(table)
	}
	return out.Bytes(), nil
}

func pickCSV(table, input string, data []byte) ([]byte, error) {
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, importInvalid(table)
	}
	source := slices.Index(rows[0], "SourceFile")
	if source < 0 {
		return nil, importInvalid(table)
	}
	picked := map[string]string{}
	for _, want := range []string{"*", input} {
		for _, row := range rows[1:] {
			if row[source] != want {
				continue
			}
			for i, name := range rows[0] {
				ok, err := importable(name)
				if err != nil {
					return nil, err
				}
				if ok && row[i] != "" {
					picked[name] = row[i]
				}
			}
		}
	}
	if len(picked) == 0 {
		return nil, importInvalid(table)
	}
	header, values := []string{"SourceFile"}, []string{"*"}
	for _, name := range rows[0] {
		if value, ok := picked[name]; ok {
			header, values = append(header, name), append(values, value)
		}
	}
	var out bytes.Buffer
	if csv.NewWriter(&out).WriteAll([][]string{header, values}) != nil {
		return nil, importInvalid(table)
	}
	return out.Bytes(), nil
}
