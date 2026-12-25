package client

import (
	"encoding/csv"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// envelope holds the keys of the answer that core owns.
var envelope = []string{"ok", "contract_version", "errors", "warnings"}

func (j *job) read() (Result, error) {
	switch j.op.Kind {
	case WellFormed:
		return j.wellFormed()
	case Validate:
		return j.validate()
	case SchemaCheck:
		return j.schemaCheck()
	case HashCheck:
		return j.hashCheck()
	case SnapCheck:
		end, err := j.start(1)
		if err != nil {
			return Result{}, err
		}
		if end.Exit == 1 && !strings.Contains(string(end.Stderr), "snappy file") {
			return Result{}, mapFailure(1, j.clean(string(end.Stderr)))
		}
		return Result{Data: facts{"valid": end.Exit == 0}}, nil
	case SortCheck:
		end, err := j.start(1)
		if err != nil {
			return Result{}, err
		}
		if len(end.Stdout) == 0 {
			return Result{}, mapFailure(end.Exit, j.clean(string(end.Stderr)))
		}
		return j.document(end.Stdout)
	}
	end, err := j.start()
	if err != nil {
		return Result{}, err
	}
	switch j.op.Kind {
	case Rows:
		return j.rows(string(end.Stdout))
	case Document:
		return j.document(end.Stdout)
	case List:
		return list(end.Stdout)
	case Names:
		names := lines(string(end.Stdout))
		return Result{Data: facts{"names": names, "count": len(names), "names_length": len(strings.Join(names, ""))}, Text: string(end.Stdout)}, nil
	case Plain:
		return Result{Data: facts{"text": string(end.Stdout), "length": len(end.Stdout)}, Text: string(end.Stdout)}, nil
	case GeoKeys:
		return geoKeys(string(end.Stdout))
	case Mime:
		return mime(end.Stdout)
	}
	return Result{}, &RuntimeError{Detail: "no decoder for " + string(j.op.Kind)}
}

func lines(text string) []string {
	found := []string{}
	for line := range strings.Lines(text) {
		found = append(found, strings.TrimRight(line, "\r\n"))
	}
	return found
}

func (j *job) rows(text string) (Result, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delimiter(j.req.Args["in"])
	if strings.HasPrefix(j.op.Call, "sqlp") {
		r.Comma = ','
	}
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil || text != "" && !strings.HasSuffix(text, "\n") {
		return Result{}, malformed("CSV")
	}
	columns := []string{}
	if len(records) > 0 {
		columns, records = records[0], records[1:]
	} else {
		records = [][]string{}
	}
	length := 0
	for _, record := range records {
		for _, cell := range record {
			length += len(cell)
		}
	}
	return Result{Data: facts{
		"columns": columns, "rows": records, "count": len(records), "column_count": len(columns), "text_length": length,
	}, Text: text}, nil
}

// document gives each key of a JSON object a place in the answer.
func (j *job) document(data []byte) (Result, error) {
	var object map[string]json.RawMessage
	if err := decodeJSON(data, &object); err != nil {
		return Result{}, err
	}
	found := facts{}
	for key, value := range object {
		if !slices.Contains(envelope, key) && key != "path" && key != "canonical_filename" {
			found[key] = value
		}
	}
	if len(found) == 0 {
		return Result{}, malformed("JSON")
	}
	return Result{Data: found, Text: table(found)}, nil
}

func table(object facts) string {
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(object)) {
		value, _ := object[key].(json.RawMessage)
		b.WriteString(key + ": " + string(value) + "\n")
	}
	return b.String()
}

func list(data []byte) (Result, error) {
	items := []json.RawMessage{}
	if err := decodeJSON(data, &items); err != nil {
		var object map[string]json.RawMessage
		if decodeJSON(data, &object) != nil {
			return Result{}, err
		}
		if json.Unmarshal(object["variables"], &items) != nil {
			return Result{}, malformed("JSON")
		}
	}
	text := ""
	for _, item := range items {
		text += string(item) + "\n"
	}
	return Result{Data: facts{"items": items, "count": len(items)}, Text: text}, nil
}

func mime(data []byte) (Result, error) {
	var answer struct {
		Meta struct {
			Type  string `json:"detected_mime_type"`
			Label string `json:"detected_label"`
			Size  string `json:"size"`
		} `json:"meta"`
	}
	if err := decodeJSON(data, &answer); err != nil {
		return Result{}, err
	}
	var size json.Number
	if json.Unmarshal([]byte(answer.Meta.Size), &size) != nil || answer.Meta.Type == "" {
		return Result{}, malformed("JSON")
	}
	return Result{Data: facts{"mime": answer.Meta.Type, "label": answer.Meta.Label, "size": size}, Text: answer.Meta.Type + "\n"}, nil
}
