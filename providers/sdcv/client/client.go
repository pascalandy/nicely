// Package client reads local StarDict dictionaries through sdcv.
package client

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	InvalidDirectory  contract.Code = "SDCV_INVALID_DIRECTORY"
	UnknownDictionary contract.Code = "SDCV_UNKNOWN_DICTIONARY"
)

type Dictionary struct {
	Name  string `json:"name"`
	Words int    `json:"wordcount,string"`
}
type Entry struct {
	Book       string  `json:"dict"`
	Word       string  `json:"word"`
	Definition *string `json:"definition"`
}
type Result struct {
	Dictionaries []Dictionary
	Entries      []Entry
}

func Read(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	var result Result
	dir := call.Args[0]
	p := wrap.Program{Name: "sdcv", Manifest: manifest, Input: dir, Timeout: 30 * time.Second}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return result, problem
	}
	fail := func(code contract.Code, key string) (Result, *contract.Outcome) {
		out := provider.Fail(call, code, "sdcv.error."+key, "sdcv.hint."+key, nil)
		return Result{}, &out
	}
	home, err := os.MkdirTemp("", "sdcv-")
	if err != nil {
		return fail(contract.Runtime, "scratch")
	}
	defer func() { _ = os.RemoveAll(home) }()
	books := home + "/books"
	if err := stage(ctx, dir, books, home); err != nil {
		return fail(InvalidDirectory, "directory")
	}
	p.Env = map[string]string{"HOME": home, "XDG_DATA_HOME": home, "XDG_CONFIG_HOME": home, "XDG_CACHE_HOME": home, "SDCV_HISTFILE": home + "/history", "SDCV_PAGER": "", "STARDICT_DATA_DIR": books, "LC_ALL": "C.UTF-8", "LANGUAGE": ""}
	p.Args = []string{"-n", "-j", "-0", "-1", "-x", "-2", books}
	list := call.Path == "sdcv list"
	book, selected := call.Flags["dictionary"]
	if list {
		p.Args = append(p.Args, "-l")
	} else {
		query, fuzzy := strings.CutPrefix(call.Args[1], "fuzzy:")
		if strings.TrimSpace(query) == "" {
			return fail(contract.UsageInvalid, "query")
		}
		if selected && book == "" {
			return fail(UnknownDictionary, "book")
		}
		if selected {
			p.Args = append(p.Args, "-u", book)
		}
		if call.Flags["exact"] == "true" {
			p.Args = append(p.Args, "-e")
		}
		if fuzzy {
			query = "/" + query
		}
		p.Args = append(p.Args, "--", query)
	}
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return result, problem
	}
	// intake.toml: an unknown book and a miss both exit 2.
	if e.Exit == 2 && book != "" && strings.TrimSuffix(string(e.Stderr), "\n") == "Unknown dictionary: "+book {
		return fail(UnknownDictionary, "book")
	}
	if len(e.Stderr) > 0 || (e.Exit != 0 && (list || e.Exit != 2 || strings.TrimSpace(string(e.Stdout)) != "[]")) {
		out := e.Failed()
		return result, &out
	}
	if !decode(e.Stdout, list, book, &result) {
		out := e.Malformed()
		return Result{}, &out
	}
	return result, nil
}

func decode(data []byte, list bool, book string, r *Result) bool {
	if !utf8.Valid(data) {
		return false
	}
	if list {
		if json.Unmarshal(data, &r.Dictionaries) != nil || r.Dictionaries == nil {
			return false
		}
		for _, d := range r.Dictionaries {
			if d.Name == "" || d.Words <= 0 {
				return false
			}
		}
		return true
	}
	if json.Unmarshal(data, &r.Entries) != nil || r.Entries == nil {
		return false
	}
	for _, e := range r.Entries {
		if e.Book == "" || e.Word == "" || e.Definition == nil || book != "" && e.Book != book {
			return false
		}
	}
	return true
}
