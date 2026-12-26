package client

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Kind names the form of the result of an operation.
type Kind string

// The kinds of a published file.
const (
	CSV      Kind = "csv"
	Headless Kind = "headless"
	Excel    Kind = "excel"
	Lines    Kind = "lines"
	Text     Kind = "text"
	JSON     Kind = "json"
	JSONL    Kind = "jsonl"
	Synth    Kind = "synth"
	SQL      Kind = "sql"
	Geo      Kind = "geo"
	Index    Kind = "index"
	Parquet  Kind = "parquet"
	XLSX     Kind = "xlsx"
	ODS      Kind = "ods"
	SQLite   Kind = "sqlite"
	Stat     Kind = "stat"
	Snappy   Kind = "snappy"
	Any      Kind = "any"
	Chart    Kind = "chart"
	Hash     Kind = "hash"
)

// The kinds of a folder, of an answer, and of a cache.
const (
	Folder      Kind = "folder"
	ValidSplit  Kind = "vsplit"
	Rows        Kind = "rows"
	Document    Kind = "document"
	List        Kind = "list"
	Names       Kind = "names"
	Plain       Kind = "plain"
	Mime        Kind = "mime"
	SortCheck   Kind = "sortcheck"
	HashCheck   Kind = "check"
	SnapCheck   Kind = "snapcheck"
	WellFormed  Kind = "rfc"
	Validate    Kind = "validate"
	SchemaCheck Kind = "vschema"
	GeoKeys     Kind = "geokeys"
	Clean       Kind = "clean"
	CacheList   Kind = "cachelist"
	CacheWrite  Kind = "cachewrite"
	CacheDelete Kind = "cachedelete"
	GeoInfo     Kind = "geoinfo"
	GeoDelete   Kind = "geodelete"
	ModelDelete Kind = "modeldelete"
	ModelForget Kind = "modelforget"
)

func (k Kind) folder() bool { return k == Folder || k == ValidSplit }

func (k Kind) cache() bool {
	switch k {
	case Clean, CacheList, CacheWrite, CacheDelete, GeoInfo, GeoDelete, ModelDelete, ModelForget:
		return true
	}
	return false
}

func (k Kind) reads() bool {
	switch k {
	case Rows, Document, List, Names, Plain, Mime, SortCheck, HashCheck, SnapCheck, WellFormed, Validate, SchemaCheck, GeoKeys:
		return true
	}
	return false
}

// Op is one operation of qsv.
//
// Call holds the words of qsv. $name is an argument, and an input is a private copy.
// $@name is a file that qsv reads in place, such as a schema, and $&name is an input that stays in place.
// $?name is an optional argument.
//
// Args names the arguments in the order of the caller. The name inputs takes each remaining word.
//
// Flags lists the flags that the operation accepts. A name alone is a switch, name= takes a value, and name@ takes a file.
// name* takes a value that is itself a switch of qsv, such as full for --full.
type Op struct {
	Call  string
	Args  string
	Kind  Kind
	Flags string
	// Keep requires one result row for each input row.
	Keep bool
	// Index builds the index of the input first, which extsort needs.
	Index bool
	// Side is the end of the name of a file that qsv writes beside its input instead of to an output.
	Side string
	// NoTrial marks a call that runs other programs, so a dry run does not start it.
	NoTrial bool
}

type flag struct {
	name                string
	value, path, choice bool
}

func (o Op) flags() []flag {
	var list []flag
	for _, item := range strings.Fields(o.Flags) {
		f := flag{name: strings.TrimRight(item, "=@*"), path: strings.HasSuffix(item, "@"), choice: strings.HasSuffix(item, "*")}
		f.value = f.path || strings.HasSuffix(item, "=")
		list = append(list, f)
	}
	return list
}

type use int

const (
	plain use = iota
	staged
	inPlace
	optional
)

// argument splits a word of Call into the name of its argument and its use.
func argument(word string) (string, use) {
	_, name, found := strings.Cut(word, "$")
	switch {
	case !found:
		return "", plain
	case strings.HasPrefix(name, "@"), strings.HasPrefix(name, "&"):
		return name[1:], inPlace
	case strings.HasPrefix(name, "?"):
		return name[1:], optional
	case name == "in", name == "in1", name == "in2", name == "inputs":
		return name, staged
	}
	return name, plain
}

// names reports whether Call holds one of these arguments.
func (o Op) names(wanted ...string) bool {
	for _, word := range strings.Fields(o.Call) {
		if name, _ := argument(word); slices.Contains(wanted, name) {
			return true
		}
	}
	return false
}

// argv builds the call. Each free word follows "--", so qsv never reads it as a flag.
func (j *job) argv() []string {
	var head, tail []string
	for _, word := range strings.Fields(j.op.Call) {
		at := strings.Index(word, "$")
		name, kind := argument(word)
		switch {
		case at < 0 && len(tail) > 0:
			tail = append(tail, word)
		case at < 0:
			head = append(head, word)
		case kind == optional && j.req.Args[name] == "":
		case at > 0 && kind == inPlace:
			head = append(head, word[:at]+platform.FileArg(j.req.Args[name]))
		case at > 0 && name == "result":
			head = append(head, word[:at]+j.result())
		case at > 0:
			head = append(head, word[:at]+j.req.Args[name])
		case name == "inputs" && kind == staged:
			tail = append(tail, j.inputs...)
		case name == "inputs":
			for _, path := range j.req.Inputs {
				tail = append(tail, platform.FileArg(path))
			}
		case name == "dir":
			tail = append(tail, j.ws.path("out"))
		case name == "out":
			tail = append(tail, j.result())
		case kind == inPlace:
			tail = append(tail, platform.FileArg(j.req.Args[name]))
		default:
			tail = append(tail, j.req.Args[name])
		}
	}
	for _, f := range j.op.flags() {
		value, set := j.req.Flags[f.name]
		switch {
		case !set || !f.value && !f.choice && value != "true":
		case f.choice:
			head = append(head, "--"+value)
		case f.path:
			head = append(head, "--"+f.name+"="+platform.FileArg(value))
		case f.value:
			head = append(head, "--"+f.name+"="+value)
		default:
			head = append(head, "--"+f.name)
		}
	}
	// A place is a pair of columns, or one column with a WKT shape.
	if place := j.req.Args["place"]; place != "" {
		if latitude, longitude, pair := strings.Cut(place, ","); pair {
			head = append(head, "--latitude="+latitude, "--longitude="+longitude)
		} else {
			head = append(head, "--geometry="+place)
		}
	}
	if strings.HasPrefix(j.op.Call, "extsort ") {
		head = append(head, "--tmp-dir="+j.ws.path("tmp"))
	}
	if !j.op.names("dir", "out", "result") && j.op.Side == "" && !j.toStdout() && j.req.Args["out"] != "" {
		head = append(head, "--output="+j.result())
	}
	if len(tail) == 0 {
		return head
	}
	return append(append(head, "--"), tail...)
}

// result is the private output file. It keeps the name of the destination, because qsv reads its extension.
func (j *job) result() string { return j.ws.path("out", filepath.Base(j.req.Args["out"])) }
