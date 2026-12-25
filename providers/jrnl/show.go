package jrnl

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/jrnl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func printEntry(call provider.Call, e client.Entry) {
	star := ""
	if e.Starred {
		star = " *"
	}
	provider.PrintLine(call, e.Date+" "+e.Time+" "+e.Title+star)
	for line := range strings.Lines(e.Body) {
		provider.PrintLine(call, "  "+strings.TrimRight(line, "\r\n"))
	}
}

func handleSearch(ctx context.Context, call provider.Call) contract.Outcome {
	from := source(call)
	found, err := tool.Search(ctx, call, from, filter(call))
	if err != nil {
		return mapError(call, err)
	}
	for _, e := range found.Entries {
		printEntry(call, e)
	}
	provider.PrintLine(call, call.Printer.T("jrnl.text.found", fields{"Number": len(found.Entries), "Total": found.Total}))
	return contract.Outcome{Data: fields{"journal": from.Journal, "count": len(found.Entries), "total": found.Total, "entries": found.Entries}}
}

type counter func(context.Context, provider.Call, client.Source, client.Filter) ([]client.Count, error)

func counting(list, item string, count counter) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		from := source(call)
		counts, err := count(ctx, call, from, filter(call))
		if err != nil {
			return mapError(call, err)
		}
		items := make([]fields, 0, len(counts))
		for _, c := range counts {
			items = append(items, fields{item: c.Name, "entries": c.Entries})
			provider.PrintLine(call, call.Printer.T("jrnl.text.count", fields{"Name": c.Name, "Number": c.Entries}))
		}
		if len(items) == 0 {
			provider.PrintLine(call, call.Printer.T("jrnl.text.nothing"))
		}
		return contract.Outcome{Data: fields{"journal": from.Journal, "count": len(items), list: items}}
	}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := tool.Journals(ctx, call, call.Flags["config"])
	if err != nil {
		return mapError(call, err)
	}
	for _, j := range found {
		line := "jrnl.text.journal"
		if j.Encrypted {
			line = "jrnl.text.journal_encrypted"
		}
		provider.PrintLine(call, call.Printer.T(line, fields{"Name": j.Name, "Path": provider.Display(j.Path)}))
	}
	return contract.Outcome{Data: fields{"config": call.Flags["config"], "count": len(found), "journals": found}}
}
