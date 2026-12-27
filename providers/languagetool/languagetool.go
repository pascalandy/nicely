// Package languagetool exposes offline grammar and text analysis.
package languagetool

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/languagetool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers local checks and read-only correction previews.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"languagetool check":     read,
		"languagetool languages": read,
		"languagetool detect":    read,
		"languagetool tags":      read,
		"languagetool unknown":   read,
		"languagetool bitext":    read,
		"languagetool profile":   read,
		"languagetool analyze":   read,
		"languagetool apply":     read,
		"languagetool tree":      read,
		"languagetool lines":     read,
	},
}

func read(ctx context.Context, call provider.Call) contract.Outcome {
	result, problem := client.Read(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	if result.Matches != nil {
		for _, match := range result.Matches {
			provider.PrintLine(call, call.Printer.T("languagetool.match", map[string]any{"Offset": match.Offset, "Message": provider.Display(match.Message), "Rule": match.Rule.ID}))
		}
		provider.PrintLine(call, call.Printer.T("languagetool.total", map[string]any{"Count": result.Count}))
		return contract.Outcome{Data: map[string]any{"count": result.Count, "matches": result.Matches}}
	}
	data := map[string]any{"count": result.Count, "report": result.Report}
	if result.Language != "" {
		data["language"] = result.Language
		provider.PrintLine(call, call.Printer.T("languagetool.detected", map[string]any{"Language": result.Language}))
	}
	provider.PrintLine(call, strings.TrimSuffix(result.Report, "\n"))
	return contract.Outcome{Data: data}
}
