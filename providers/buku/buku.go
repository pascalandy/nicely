// Package buku provides local commands that save, find, change, and exchange the bookmarks of buku.
package buku

import (
	"context"
	"embed"
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the buku commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"buku tag list": handleTags, "buku random": reading(random), "buku swap": handleOrder, "buku reorder": handleOrder,
	"buku list": reading(list), "buku search": reading(search), "buku tagged": reading(tagged),
	"buku add": handleAdd, "buku update": handleUpdate, "buku remove": handleRemove, "buku tag rename": handleRename,
	"buku import": handleImport, "buku export": handleExport,
}}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func target(call provider.Call) client.Write {
	return client.Write{Database: call.Flags["database"], Dry: on(call, "dry-run"), Force: on(call, "force")}
}

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var refused *client.CodeError
	var invalid *client.InvalidError
	var consent *client.ConsentError
	var overwrite *client.OverwriteError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &refused):
		name := strings.ToLower(strings.TrimPrefix(string(refused.Code), "BUKU_"))
		return provider.Fail(call, refused.Code, "buku.error."+name, "buku.hint."+name, fields{"Detail": provider.Display(refused.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "buku.error.invalid", "buku.hint."+invalid.Hint, fields{"Detail": provider.Display(invalid.Detail)})
	case errors.As(err, &consent):
		return provider.Fail(call, contract.ConfirmationRequired, "buku.consent.remove", "buku.consent.hint", fields{"Total": consent.Count})
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	return provider.Fail(call, contract.Runtime, "buku.error.runtime", "buku.hint.runtime", nil)
}

// agreed runs a write, and runs it once more after a human typed yes.
func agreed[T any](ctx context.Context, call provider.Call, work func(client.Write) (T, error)) (T, *contract.Outcome) {
	w := target(call)
	result, err := work(w)
	var consent *client.ConsentError
	var overwrite *client.OverwriteError
	if call.Mode == contract.Interactive && !w.Dry && (errors.As(err, &consent) || errors.As(err, &overwrite)) {
		yes := false
		if overwrite != nil {
			allowed, denied := provider.ConfirmOverwrite(ctx, call, overwrite.Path)
			if !allowed {
				return result, &denied
			}
			yes = true
		} else {
			p := call.Printer
			said, asked := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
				Question: p.T("buku.consent.ask"),
				Facts:    []tui.Fact{{Label: p.T("buku.consent.label"), Value: strconv.Itoa(consent.Count)}},
				Choices:  p.T("confirm.choices"),
				Yes:      p.T("confirm.yes"),
			})
			yes = asked == nil && said
		}
		if yes {
			w.Force = true
			result, err = work(w)
		}
	}
	if err != nil {
		out := failure(call, err)
		return result, &out
	}
	return result, nil
}

func show(call provider.Call, bookmarks []client.Bookmark) {
	for _, b := range bookmarks {
		line := strconv.Itoa(b.Index) + ". " + b.Title
		if b.Title == "" {
			line = strconv.Itoa(b.Index) + "."
		}
		provider.PrintLine(call, printable(line))
		provider.PrintLine(call, "   > "+printable(b.URL))
		if len(b.Tags) > 0 {
			provider.PrintLine(call, "   # "+printable(strings.Join(b.Tags, ", ")))
		}
		for line := range strings.Lines(b.Note) {
			provider.PrintLine(call, "   + "+printable(strings.TrimRight(line, "\r\n")))
		}
	}
}

// reading answers with the found bookmarks, up to the limit of the caller.
func reading(find func(context.Context, provider.Call) (client.Found, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		limit := 0
		if word, given := call.Flags["limit"]; given {
			var err error
			if limit, err = strconv.Atoi(word); err != nil || limit < 1 {
				return failure(call, &client.InvalidError{Hint: "limit", Detail: word})
			}
		}
		found, err := find(ctx, call)
		if err != nil {
			return failure(call, err)
		}
		shown := found.Bookmarks
		if limit > 0 && limit < len(shown) {
			shown = shown[:limit]
		}
		show(call, shown)
		provider.PrintLine(call, call.Printer.T("buku.text.found", fields{"Number": len(shown), "Total": len(found.Bookmarks)}))
		return contract.Outcome{Data: fields{"database": found.Database, "count": len(shown), "total": len(found.Bookmarks), "bookmarks": shown}}
	}
}

func list(ctx context.Context, call provider.Call) (client.Found, error) {
	return tool.List(ctx, call, call.Flags["database"], call.Args)
}

func search(ctx context.Context, call provider.Call) (client.Found, error) {
	return tool.Search(ctx, call, call.Flags["database"], client.Query{Words: call.Args, All: on(call, "all"), Regex: on(call, "regex"), Deep: on(call, "deep")})
}

func tagged(ctx context.Context, call provider.Call) (client.Found, error) {
	return tool.Tagged(ctx, call, call.Flags["database"], call.Args, on(call, "all"))
}

// printable keeps the control characters of a saved page away from the terminal.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
