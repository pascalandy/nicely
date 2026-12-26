// Package pdfgrep provides local commands that search the text of PDF files with pdfgrep.
package pdfgrep

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/pdfgrep/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the pdfgrep commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"pdfgrep search": search, "pdfgrep matches": search, "pdfgrep count": search, "pdfgrep pages": search,
	"pdfgrep files": search, "pdfgrep without": search, "pdfgrep check": search,
}}

type fields = map[string]any

// jobs gives the client method of each command.
var jobs = map[string]func(client.Client, context.Context, provider.Call, client.Request) (client.Result, error){
	"search": client.Client.Search, "matches": client.Client.Matches, "count": client.Client.Count, "pages": client.Client.Pages,
	"files": client.Client.Files, "without": client.Client.Without, "check": client.Client.Check,
}

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var bad *client.DocumentError
	var pattern *client.PatternError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &bad):
		return provider.Fail(call, client.CodeInputInvalid, "pdfgrep.error.document", "pdfgrep.hint.document", fields{"Path": provider.Display(bad.Path)})
	case errors.As(err, &pattern):
		return provider.Fail(call, client.CodePatternInvalid, "pdfgrep.error.pattern", "pdfgrep.hint.regexp", fields{"Detail": i18n.Clip(pattern.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "pdfgrep.error.invalid", "pdfgrep.hint."+invalid.Hint, fields{"Detail": i18n.Clip(call.Printer.T("pdfgrep.detail."+invalid.Detail, invalid.Values))})
	}
	return provider.Fail(call, contract.Runtime, "pdfgrep.error.runtime", "pdfgrep.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	f, l := call.Flags, call.Lists
	on := func(name string) bool { return f[name] == "true" }
	return client.Request{
		Pattern: call.Args[0], Paths: call.Args[1:],
		Also: l["also"], PatternFile: f["pattern-file"], Include: l["include"], Exclude: l["exclude"],
		MaxCount: f["max-count"], Pages: f["pages"], Before: f["before"], After: f["after"],
		Fixed: on("fixed-strings"), Perl: on("perl-regexp"), IgnoreCase: on("ignore-case"),
		Recursive: on("recursive"), Labels: on("page-labels"),
	}
}

// plain keeps the text of a document on one line, without a control character.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsGraphic(r):
			return unicode.ReplacementChar
		}
		return r
	}, text)
}

func place(page int, label string) string {
	if page > 0 {
		return strconv.Itoa(page)
	}
	return plain(label)
}

// list never gives null in the answer.
func list[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func distinct[T any](items []T, file func(T) string) int {
	seen := map[string]bool{}
	for _, item := range items {
		if name := file(item); name != "" {
			seen[name] = true
		}
	}
	return len(seen)
}

func search(ctx context.Context, call provider.Call) contract.Outcome {
	for _, name := range []string{"pattern-file", "max-count", "pages", "before", "after"} {
		if value, given := call.Flags[name]; given && value == "" {
			return failure(call, &client.InvalidError{Hint: "empty", Detail: "empty", Values: fields{"Flag": "--" + name}})
		}
	}
	verb := strings.TrimPrefix(call.Path, "pdfgrep ")
	res, err := jobs[verb](client.Client{Manifest: manifest}, ctx, call, request(call))
	if err != nil {
		return failure(call, err)
	}
	say := func(id string, data fields) { provider.PrintLine(call, call.Printer.T("pdfgrep.text."+id, data)) }
	data := fields{}
	if verb != "check" {
		data["count"] = res.Total()
	}
	switch verb {
	case "search", "matches":
		data["lines"] = list(res.Lines)
		data["files_matched"] = distinct(res.Lines, func(l client.Line) string { return l.File })
		if verb == "search" {
			data["context_lines"] = len(res.Lines) - res.Total()
		}
		if page := res.FirstPage(); page > 0 {
			data["first_page"] = page
		}
		for _, l := range res.Lines {
			id := "line"
			if l.Context {
				id = "context"
			}
			say(id, fields{"File": plain(l.File), "Page": place(l.Page, l.Label), "Text": plain(l.Text)})
		}
	case "count":
		data["files"], data["files_searched"] = list(res.Counts), len(res.Counts)
		data["files_matched"] = distinct(res.Counts, func(c client.FileCount) string {
			if c.Count == 0 {
				return ""
			}
			return c.File
		})
		for _, c := range res.Counts {
			say("count", fields{"File": plain(c.File), "Matches": c.Count})
		}
	case "pages":
		data["pages"], data["pages_matched"] = list(res.Pages), len(res.Pages)
		data["files_matched"] = distinct(res.Pages, func(p client.PageCount) string { return p.File })
		for _, p := range res.Pages {
			say("page", fields{"File": plain(p.File), "Page": place(p.Page, p.Label), "Matches": p.Count})
		}
	case "files", "without":
		data["files"] = list(res.Files)
		for _, file := range res.Files {
			say("file", fields{"File": plain(file)})
		}
	case "check":
		data["found"] = res.Found
		if res.Found {
			say("found", nil)
		}
	}
	if verb == "without" && len(res.Files) == 0 {
		say("none_without", nil)
	} else if verb != "without" && !res.Found && res.Total() == 0 {
		say("no_match", nil)
	}
	problems(data, res.Problems, say)
	return contract.Outcome{Data: data}
}

func problems(data fields, found []client.Problem, say func(string, fields)) {
	counts := map[string]int{}
	for _, p := range found {
		counts[p.Kind]++
	}
	data["problems"] = list(found)
	for _, kind := range []struct{ name, key string }{
		{"unreadable", "paths_unreadable"}, {"unreadable_page", "pages_unreadable"}, {"no_text", "files_without_text"},
	} {
		data[kind.key] = counts[kind.name]
		if counts[kind.name] > 0 {
			say(kind.key, fields{"Total": counts[kind.name]})
		}
	}
}
