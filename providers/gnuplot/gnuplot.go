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

// Provider registers the batch commands.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{"gnuplot plot": draw, "gnuplot script": draw, "gnuplot call": draw, "gnuplot load": draw, "gnuplot data": draw, "gnuplot surface": draw, "gnuplot stats": analyze, "gnuplot fit": analyze, "gnuplot save": write, "gnuplot render": write},
}

func draw(ctx context.Context, call provider.Call) contract.Outcome {
	chart, problem := client.Draw(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(call, call.Printer.T("gnuplot.chart", map[string]any{"Chart": chart.Text}))
	return contract.Outcome{Data: map[string]any{"chart": chart.Text, "marks": chart.Marks, "chart_crc32": crc32.ChecksumIEEE([]byte(chart.Text))}}
}

func analyze(ctx context.Context, c provider.Call) contract.Outcome {
	data, problem := client.Analyze(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	key := "gnuplot.statistics"
	if c.Path == "gnuplot fit" {
		key = "gnuplot.fitted"
	}
	provider.PrintLine(c, c.Printer.T(key, data))
	return contract.Outcome{Data: data}
}

func write(ctx context.Context, c provider.Call) contract.Outcome {
	a, problem := client.Render(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	path := a.Output.Path
	fields := map[string]any{"Path": provider.Display(path)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("gnuplot.preview", fields))
		return contract.Outcome{Data: map[string]any{"output": path, "dry_run": true, "overwrite": a.Output.Replace, "pending_checks": provider.PendingWrite(c.Printer, a.Output.Replace)}}
	}
	if a.Output.Replace && c.Flags["force"] != "true" {
		if yes, out := provider.ConfirmOverwrite(ctx, c, path); !yes {
			return out
		}
	}
	n, err := a.Publish()
	if err != nil {
		return provider.Fail(c, contract.Runtime, "gnuplot.failed", "gnuplot.retry", nil)
	}
	provider.PrintLine(c, c.Printer.T("gnuplot.written", fields))
	return contract.Outcome{Data: map[string]any{"output": path, "bytes_written": n, "crc32": crc32.ChecksumIEEE(a.Content)}}
}
