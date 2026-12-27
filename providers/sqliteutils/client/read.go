package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strconv"
	"strings"
	"text/tabwriter"
)

func (s *session) perform(db, dir string) error {
	args, err := s.arguments(db, dir)
	if err != nil {
		return err
	}
	if s.result.Write {
		var before snapshot
		if s.result.Replace {
			before, err = s.snapshot(db, true)
			if err != nil {
				return err
			}
		}
		if err = s.write(db, args); err != nil {
			return err
		}
		return s.preserved(db, before)
	}
	text, err := s.run(args...)
	if err != nil {
		return err
	}
	r := &s.result
	r.Text = text
	switch s.job {
	case "schema":
		if strings.TrimSpace(text) != "" && !strings.HasSuffix(strings.TrimSpace(text), ";") {
			return errMalformed
		}
		r.Count = 1
	case "dump":
		if !strings.HasPrefix(text, "BEGIN TRANSACTION;") || !strings.HasSuffix(strings.TrimSpace(text), "COMMIT;") {
			return errMalformed
		}
		r.Count = 1
	case "analyze-tables":
		text, err = s.run("query", db, `select a.* from _analyze_tables_ a join pragma_table_info(:tbl) p
 on p.name=a."column" where a."table"=:tbl order by p.cid`, "-p", "tbl", s.call.Args[1])
		if err != nil {
			return err
		}
		if err = s.decode(text); err != nil {
			return err
		}
		if r.Count != len(s.headers) || r.Count == 0 {
			return errMalformed
		}
		for i, row := range r.Rows {
			var name string
			if json.Unmarshal(row["column"], &name) != nil || name != s.headers[i] {
				return errMalformed
			}
			for _, key := range []string{"total_rows", "num_null", "num_blank", "num_distinct"} {
				var n *int64
				if json.Unmarshal(row[key], &n) != nil || n == nil {
					return errMalformed
				}
			}
		}
	default:
		return s.decode(text)
	}
	return nil
}

func (s *session) decode(text string) error {
	r := &s.result
	if json.Unmarshal([]byte(text), &r.Rows) != nil || r.Rows == nil {
		return errMalformed
	}
	for _, row := range r.Rows {
		if len(row) == 0 {
			return errMalformed
		}
	}
	f := s.call.Flags

	if v := f["offset"]; s.job == "search" && v != "" {
		n, _ := strconv.Atoi(v)
		r.Rows = r.Rows[min(n, len(r.Rows)):]
	}
	r.Count = len(r.Rows)
	if r.Count > 0 {
		r.Columns = len(r.Rows[0])
	}
	format := f["format"]
	if format == "" || format == "json" {
		b, err := json.Marshal(r.Rows)
		r.Text = string(b)
		return err
	}
	if format == "nl" {
		var out bytes.Buffer
		for _, row := range r.Rows {
			if err := json.NewEncoder(&out).Encode(row); err != nil {
				return err
			}
		}
		r.Text = out.String()
	} else {
		names := columnNames(text)
		if r.Count == 0 {
			names = nil
			if format == "csv" || format == "tsv" {
				names = s.headers
				r.Columns = len(names)
			}
		}
		var err error
		r.Text, err = render(names, r.Rows, format)
		if err != nil {
			return err
		}
	}
	r.Metrics["text_bytes"] = int64(len(r.Text))
	return nil
}

// Preserve SELECT order independently of Go map iteration.
func columnNames(text string) []string {
	d := json.NewDecoder(strings.NewReader(text))
	_, _ = d.Token()
	if !d.More() {
		return nil
	}
	_, _ = d.Token()
	var names []string
	for d.More() {
		key, _ := d.Token()
		names = append(names, key.(string))
		var raw json.RawMessage
		_ = d.Decode(&raw)
	}
	return names
}

func render(names []string, rows []map[string]json.RawMessage, format string) (string, error) {
	if len(names) == 0 {
		return "", nil
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if format == "tsv" {
		w.Comma = '\t'
	}
	table := tabwriter.NewWriter(&out, 0, 4, 2, ' ', 0)
	escape := strings.NewReplacer("\t", "\\t", "\v", "\\v", "\f", "\\f", "\r", "\\r", "\n", "\\n")
	line := func(values []string) error {
		if format == "table" {
			escaped := make([]string, len(values))
			for i, v := range values {
				escaped[i] = escape.Replace(v)
			}
			_, err := table.Write([]byte(strings.Join(escaped, "\t") + "\n"))
			return err
		}
		return w.Write(values)
	}
	if err := line(names); err != nil {
		return "", err
	}
	for _, row := range rows {
		var values []string
		for _, k := range names {
			raw := row[k]
			value := string(raw)
			if value == "null" {
				value = ""
			} else if len(raw) > 0 && raw[0] == '"' {
				if err := json.Unmarshal(raw, &value); err != nil {
					return "", errMalformed
				}
			}
			values = append(values, value)
		}
		if err := line(values); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := table.Flush(); err != nil {
		return "", err
	}
	return out.String(), w.Error()
}
