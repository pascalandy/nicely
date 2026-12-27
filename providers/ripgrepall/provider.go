// Package ripgrepall searches the text of local documents, archives, and media.
package ripgrepall

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/ripgrepall/client"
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

var tool = client.Client{Manifest: manifest}

// Provider registers the ripgrepall commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"ripgrepall search":      find(tool.Search),
	"ripgrepall count":       find(tool.Count),
	"ripgrepall occurrences": find(tool.Occurrences),
	"ripgrepall matching":    find(tool.Matching),
	"ripgrepall unmatched":   find(tool.Unmatched),
	"ripgrepall exists":      find(tool.Exists),
	"ripgrepall stats":       find(tool.Stats),
	"ripgrepall files":       files,
	"ripgrepall adapters":    list(tool.Adapters),
	"ripgrepall types":       list(tool.Types),
	"ripgrepall schema":      schema,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var pattern *client.PatternError
	var path *client.PathError
	var file *client.UnreadableError
	fail := func(code contract.Code, id string, data fields) contract.Outcome {
		return provider.Fail(call, code, "ripgrepall."+id, "ripgrepall."+id+"_hint", data)
	}
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &pattern):
		return fail(client.CodePatternInvalid, "pattern", fields{"Detail": i18n.Clip(pattern.Detail)})
	case errors.As(err, &path):
		return fail(client.CodePathInvalid, "path", fields{"Path": provider.Display(path.Path)})
	case errors.As(err, &file):
		return fail(client.CodeFileUnreadable, "file", fields{"Path": provider.Display(file.Path), "Reason": i18n.Clip(file.Reason)})
	}
	return fail(contract.Runtime, "scratch", nil)
}

type search = func(ctx context.Context, call provider.Call, pattern, path string) (client.Found, error)

func find(run search) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		return answer(call, func() (client.Found, error) { return run(ctx, call, call.Args[0], call.Args[1]) })
	}
}

func files(ctx context.Context, call provider.Call) contract.Outcome {
	return answer(call, func() (client.Found, error) { return tool.Files(ctx, call, call.Args[0]) })
}

func answer(call provider.Call, run func() (client.Found, error)) contract.Outcome {
	found, err := run()
	if err != nil {
		return failure(call, err)
	}
	skipped := append([]client.Skip{}, found.Skipped...)
	data := fields{"count": found.Count, "entries": found.Entries, "skipped": skipped}
	for _, e := range found.Entries {
		text := plain(e.Path)
		if e.Line != nil {
			text += ":" + strconv.Itoa(*e.Line) + ": " + plain(*e.Text)
		}
		if e.Count != nil {
			text += ": " + strconv.Itoa(*e.Count)
		}
		provider.PrintLine(call, text)
	}
	if t := found.Totals; t != nil {
		data["matches"], data["files"], data["bytes"] = t.Matches, t.Files, t.Bytes
		provider.PrintLine(call, call.Printer.T("ripgrepall.details", fields{"Matches": t.Matches, "Files": t.Files, "Bytes": t.Bytes}))
	}
	total(call, found.Count)
	out := contract.Outcome{Data: data}
	if len(skipped) > 0 {
		names := make([]string, len(skipped))
		for i, s := range skipped {
			names[i] = provider.Display(s.Path) + ": " + s.Reason
		}
		out.Warnings = []contract.Problem{{
			Code:    client.WarnFilesSkipped,
			Message: call.Printer.N("ripgrepall.skipped", len(skipped), fields{"Detail": i18n.Clip(strings.Join(names, "; "))}),
			Hint:    call.Printer.T("ripgrepall.skipped_hint", nil),
		}}
	}
	return out
}

func list(run func(context.Context, provider.Call) ([]string, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		names, err := run(ctx, call)
		if err != nil {
			return failure(call, err)
		}
		for _, name := range names {
			provider.PrintLine(call, plain(name))
		}
		total(call, len(names))
		return contract.Outcome{Data: fields{"count": len(names), "names": names}}
	}
}

func schema(ctx context.Context, call provider.Call) contract.Outcome {
	s, err := tool.Schema(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, string(raw))
	return contract.Outcome{Data: fields{"count": len(s["properties"].(map[string]any)), "schema": s}}
}

func total(call provider.Call, n int) {
	provider.PrintLine(call, call.Printer.T("ripgrepall.total", fields{"Count": n}))
}

// plain keeps a printable text as it is. It escapes a text with a control character, which could change the terminal.
func plain(s string) string {
	for _, r := range s {
		if r != '\t' && !unicode.IsPrint(r) {
			return strconv.QuoteToGraphic(s)
		}
	}
	return s
}
