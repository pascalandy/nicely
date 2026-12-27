// Package gnuplot draws local text charts.
package gnuplot

import (
	"context"
	"embed"
	"hash/crc32"

	"github.com/pascalandy/nicely/providers/gnuplot/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the three batch input modes.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{"gnuplot plot": draw, "gnuplot script": draw, "gnuplot call": draw},
}

func draw(ctx context.Context, call provider.Call) contract.Outcome {
	chart, problem := client.Draw(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(call, call.Printer.T("gnuplot.chart", map[string]any{"Chart": chart.Text}))
	return contract.Outcome{Data: map[string]any{"chart": chart.Text, "marks": chart.Marks, "chart_crc32": crc32.ChecksumIEEE([]byte(chart.Text))}}
}
