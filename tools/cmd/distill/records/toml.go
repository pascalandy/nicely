package records

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type Table struct {
	file, path, job string
	data            map[string]any
	seen            map[string]bool
	issues          *[]Diagnostic
}

func (r Table) WithJob(job string) Table { r.job = job; return r }

func (r Table) Has(key string) bool { _, present := r.data[key]; return present }

func (r Table) Table(key string, required bool) Table {
	v, present := r.value(key, required)
	values, ok := v.(map[string]any)
	if present && !ok {
		r.Issue(key, "expected a table")
	}
	return Table{r.file, r.path + key + ".", "", values, map[string]bool{}, r.issues}
}

func ParseTable(file string, data []byte) (Table, []Diagnostic) {
	var values map[string]any
	var issues []Diagnostic
	if _, err := toml.Decode(string(data), &values); err != nil {
		field := "record"
		if pe, ok := errors.AsType[toml.ParseError](err); ok && pe.LastKey != "" {
			field = pe.LastKey
		}
		return Table{}, []Diagnostic{{File: file, Field: field, Message: err.Error()}}
	}
	return Table{file: file, data: values, seen: map[string]bool{}, issues: &issues}, nil
}

func (r Table) Issue(key, message string) {
	field := r.path + key
	for _, d := range *r.issues {
		if d.Field == field && d.Job == r.job {
			return
		}
	}
	*r.issues = append(*r.issues, Diagnostic{r.file, field, r.job, message})
}

func (r Table) value(key string, required bool) (any, bool) {
	r.seen[key] = true
	v, ok := r.data[key]
	if !ok && required {
		r.Issue(key, "required field is absent")
	}
	return v, ok
}

func (r Table) String(key string, required bool) string {
	v, present := r.value(key, required)
	if !present {
		return ""
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		r.Issue(key, "expected a nonempty string")
	}
	return s
}

func (r Table) Positive(key string, required bool) int {
	v, present := r.value(key, required)
	if !present {
		return 0
	}
	n, ok := v.(int64)
	if !ok || n < 1 {
		r.Issue(key, "expected a positive integer")
	}
	return int(n)
}

func (r Table) Strings(key string, required, unique bool) []string {
	v, present := r.value(key, required)
	if !present {
		return nil
	}
	values, ok := v.([]any)
	if !ok {
		r.Issue(key, "expected an array of strings")
		return nil
	}
	result, seen := []string{}, map[string]bool{}
	for _, value := range values {
		s, ok := value.(string)
		if !ok || strings.TrimSpace(s) == "" || (unique && seen[s]) {
			r.Issue(key, "expected nonempty strings without duplicate identities")
		}
		result, seen[s] = append(result, s), true
	}
	return result
}

func (r Table) Tables(key string, required bool) []Table {
	v, present := r.value(key, required)
	if !present {
		return nil
	}
	values, ok := v.([]map[string]any)
	if entries, isArray := v.([]any); isArray {
		ok = true
		for i, entry := range entries {
			table, valid := entry.(map[string]any)
			if !valid {
				r.Issue(fmt.Sprintf("%s[%d]", key, i), "expected a table")
				return nil
			}
			values = append(values, table)
		}
	}
	if !ok {
		r.Issue(key, "expected an array of tables")
		return nil
	}
	var result []Table
	for i, value := range values {
		job, _ := value["id"].(string)
		result = append(result, Table{r.file, fmt.Sprintf("%s%s[%d].", r.path, key, i), job, value, map[string]bool{}, r.issues})
	}
	return result
}

func (r Table) Finish() []Diagnostic {
	for _, key := range slices.Sorted(maps.Keys(r.data)) {
		if !r.seen[key] {
			r.Issue(key, "unknown field")
		}
	}
	return *r.issues
}

func (r Table) ReadVersions() Versions {
	v := Versions{r.Positive("format_version", true), r.Positive("contract_version", true)}
	if v.FormatVersion != 1 {
		r.Issue("format_version", "unsupported format version; expected 1")
	}
	if v.ContractVersion != 1 {
		r.Issue("contract_version", "unsupported contract version; expected 1")
	}
	return v
}

func (r Table) Hash(key string, length int, required bool) string {
	s := r.String(key, required)
	if (required || s != "") && (len(s) != length || strings.Trim(s, "0123456789abcdef") != "") {
		r.Issue(key, fmt.Sprintf("expected %d lowercase hexadecimal characters", length))
	}
	return s
}
