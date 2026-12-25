package client

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// othersName is the row in which dust adds up the types over the limit.
const othersName = "(others)"

// Entry is one row of a report. Depth 1 is directly under the root.
type Entry struct {
	Name  string
	Depth int
	Value int64
}

// Report is the typed form of the JSON tree of dust.
type Report struct {
	// Root is the measured path, or "(total)" when there are several.
	Root    string
	Total   int64
	Entries []Entry
	// Others is the sum of the types over the limit.
	Others int64
	// LimitReached says that the report may leave entries out. The total still counts them.
	LimitReached bool
	// NonUTF8 counts the names in which dust replaced bytes that are not UTF-8.
	NonUTF8 int
	// Problems holds what dust could not measure.
	Problems []string
}

type node struct {
	Size     *string `json:"size"`
	Name     *string `json:"name"`
	Children *[]node `json:"children"`
}

func parse(stdout []byte, op Operation, limit int) (Report, error) {
	decoder := json.NewDecoder(bytes.NewReader(stdout))
	var root node
	if decoder.Decode(&root) != nil {
		return Report{}, runtimeError()
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Report{}, runtimeError()
	}
	report := Report{Entries: []Entry{}}
	if !report.add(root, 0, op.Plain) {
		return Report{}, runtimeError()
	}
	report.Root, report.Total = report.Entries[0].Name, report.Entries[0].Value
	report.Entries = report.Entries[1:]
	report.LimitReached = len(report.Entries) >= limit
	if slices.Equal(op.Flags, FileTypes.Flags) {
		report.takeOthers()
	}
	return report, nil
}

// add flattens the tree in its order, the largest entry first.
func (r *Report) add(n node, depth int, plain bool) bool {
	if n.Size == nil || n.Name == nil || n.Children == nil {
		return false
	}
	digits, unit := strings.CutSuffix(*n.Size, "B")
	value, err := strconv.ParseUint(digits, 10, 63)
	if err != nil || unit == plain {
		return false
	}
	if strings.ContainsRune(*n.Name, utf8.RuneError) {
		r.NonUTF8++
	}
	r.Entries = append(r.Entries, Entry{Name: *n.Name, Depth: depth, Value: int64(value)})
	for _, child := range *n.Children {
		if !r.add(child, depth+1, plain) {
			return false
		}
	}
	return true
}

// takeOthers moves the sum of the left out types to its own field. That row
// alone says that dust left types out. A real type starts with a dot, or is "(no extension)".
func (r *Report) takeOthers() {
	r.LimitReached = false
	r.Entries = slices.DeleteFunc(r.Entries, func(e Entry) bool {
		if e.Name != othersName {
			return false
		}
		r.Others, r.LimitReached = e.Value, true
		return true
	})
}

// keep drops each entry that is surely of the other kind. An entry that is
// gone since the measure stays.
func (r *Report) keep(kind Kind, follow bool) {
	stat := os.Lstat
	if follow {
		stat = os.Stat
	}
	r.Entries = slices.DeleteFunc(r.Entries, func(e Entry) bool {
		info, err := stat(e.Name)
		return err == nil && info.IsDir() != (kind == FolderKind)
	})
}
