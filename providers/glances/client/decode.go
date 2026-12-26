package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Snapshot holds the statistics of one refresh.
type Snapshot struct {
	Plugins []string
	// Stats holds the answer of each plugin, an object or an array of objects.
	Stats map[string]json.RawMessage
	// Empty names the plugins that found nothing on this machine.
	Empty []string
	// Failed names the plugins that glances could not start or read.
	Failed []string
}

func decodeSnapshot(stdout []byte, names []string) (Snapshot, error) {
	lines := bytes.Split(bytes.TrimSpace(stdout), []byte("\n"))
	got := Snapshot{Plugins: names, Empty: []string{}, Failed: []string{}}
	if len(lines) != 2 || json.Unmarshal(lines[1], &got.Stats) != nil || got.Stats == nil {
		return Snapshot{}, runtimeError()
	}
	// _errors names the failed plugins, which have no entry of their own.
	delete(got.Stats, "_errors")
	for _, name := range names {
		value, found := got.Stats[name]
		switch text := string(value); {
		case !found:
			got.Failed = append(got.Failed, name)
		case text == "[]" || text == "{}":
			got.Empty = append(got.Empty, name)
		case text[0] != '[' && text[0] != '{':
			return Snapshot{}, runtimeError()
		}
	}
	if len(got.Stats)+len(got.Failed) != len(names) {
		return Snapshot{}, runtimeError()
	}
	return got, nil
}

// stat is one selection of glances sample: a plugin, or one field of it.
type stat struct{ text, plugin, field string }

var fieldName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func parseStats(values []string) ([]stat, error) {
	var picks []stat
	for _, value := range values {
		plugin, field, dotted := strings.Cut(value, ".")
		if dotted && !fieldName.MatchString(field) {
			return nil, Usage("bad_stat", value)
		}
		if !Lookup(plugin).Sample {
			return nil, Usage("unknown_plugin", plugin)
		}
		// A whole plugin already holds each of its fields.
		if slices.ContainsFunc(picks, func(p stat) bool { return p.text == value || p.plugin == plugin && (p.field == "" || !dotted) }) {
			return nil, Usage("repeated_stat", value)
		}
		picks = append(picks, stat{value, plugin, field})
	}
	return picks, nil
}

// Table holds rows of values as glances prints them.
type Table struct {
	Columns []string
	Rows    [][]string
	// Empty names the selections without a column.
	Empty []string
}

// absent is the value of glances for an unknown field or an item that went away.
const absent = "N/A"

func decodeTable(stdout []byte, picks []stat, samples int) (Table, error) {
	if !utf8.Valid(stdout) {
		return Table{}, runtimeError()
	}
	if len(bytes.TrimSpace(stdout)) == 0 {
		return Table{}, &Error{Code: CodeNoData, Reason: "no_data"}
	}
	records, err := csv.NewReader(bytes.NewReader(stdout)).ReadAll()
	if err != nil || len(records) != samples+1 {
		return Table{}, runtimeError()
	}
	got, matched := Table{Columns: records[0], Rows: records[1:], Empty: []string{}}, 0
	for _, pick := range picks {
		found, known := false, false
		for i, column := range got.Columns {
			if !strings.HasPrefix(column, pick.plugin+".") || pick.field != "" && !strings.HasSuffix(column, "."+pick.field) {
				continue
			}
			found = true
			matched++
			known = known || slices.ContainsFunc(got.Rows, func(row []string) bool { return row[i] != absent })
		}
		switch {
		case !found:
			got.Empty = append(got.Empty, pick.text)
		case !known && pick.field != "":
			return Table{}, &Error{Code: CodeStatNotFound, Reason: "stat_not_found", Value: pick.text}
		}
	}
	if matched < len(got.Columns) {
		return Table{}, runtimeError()
	}
	return got, nil
}

func decodeModules(stdout []byte) (found, exporters []string, err error) {
	first, second, _ := strings.Cut(strings.TrimSpace(string(stdout)), "\n")
	names, ok := strings.CutPrefix(first, "Plugins list: ")
	exports, also := strings.CutPrefix(second, "Exporters list: ")
	if !ok || !also {
		return nil, nil, runtimeError()
	}
	found, exporters = strings.Split(names, ", "), strings.Split(exports, ", ")
	for _, name := range slices.Concat(found, exporters) {
		if !fieldName.MatchString(name) {
			return nil, nil, runtimeError()
		}
	}
	return found, exporters, nil
}

// isSummary checks that the built-in summary holds each of its parts.
func isSummary(text string) bool {
	for _, part := range []string{"Uptime: ", "LOAD ", "CPU ", "MEM ", "TOP PROCESS by CPU", "TOP PROCESS by MEM"} {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
