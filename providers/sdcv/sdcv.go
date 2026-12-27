// Package sdcv exposes offline dictionary lookup.
package sdcv

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/sdcv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"sdcv list": read, "sdcv lookup": read}}

type fields = map[string]any

func read(ctx context.Context, call provider.Call) contract.Outcome {
	result, problem := client.Read(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	print := func(key string, data fields) { provider.PrintLine(call, call.Printer.T("sdcv.text."+key, data)) }
	if call.Path == "sdcv list" {
		for _, d := range result.Dictionaries {
			print("book", fields{"Name": provider.Display(d.Name), "Words": d.Words})
		}
		if len(result.Dictionaries) == 0 {
			print("empty", nil)
		}
		return contract.Outcome{Data: fields{"count": len(result.Dictionaries), "dictionaries": result.Dictionaries}}
	}
	for _, e := range result.Entries {
		print("entry", fields{"Word": provider.Display(e.Word), "Book": provider.Display(e.Book), "Definition": provider.Display(*e.Definition)})
	}
	if len(result.Entries) == 0 {
		print("miss", nil)
	}
	return contract.Outcome{Data: fields{"count": len(result.Entries), "entries": result.Entries}}
}
