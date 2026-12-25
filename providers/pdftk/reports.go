package pdftk

import (
	"context"
	"fmt"

	"github.com/pascalandy/nicely/providers/pdftk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// list keeps an absent list from becoming null in JSON.
func list[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func burst(ctx context.Context, call provider.Call) contract.Outcome {
	pattern := call.Flags["pattern"]
	if pattern == "" {
		pattern = "pg_%04d.pdf"
	}
	return folder(ctx, call, func(c *client.Client, f client.Folder) (client.Files, error) {
		return c.Burst(f, call.Args[0], pattern)
	})
}

func unpack(ctx context.Context, call provider.Call) contract.Outcome {
	return folder(ctx, call, func(c *client.Client, f client.Folder) (client.Files, error) { return c.Unpack(f, call.Args[0]) })
}

func folder(ctx context.Context, call provider.Call, run func(*client.Client, client.Folder) (client.Files, error)) contract.Outcome {
	c, err := client.New(ctx, call, manifest)
	if err != nil {
		return failure(call, err)
	}
	f := client.Folder{Path: call.Args[1], DryRun: on(call, "dry-run")}
	out, err := run(c, f)
	if err != nil {
		return failure(call, err)
	}
	data := fields{"folder": f.Path, "files": list(out.Names), "count": len(out.Names), "pages": out.Pages, "restricted_input": out.Restricted}
	if verb(call) == "unpack" {
		data["lost_files"] = out.Lost
	}
	text := "pdftk.text.files"
	if f.DryRun {
		text = "pdftk.text.files.plan"
		data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(call.Printer, false)
	} else {
		data["bytes_written"] = out.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Folder": provider.Display(f.Path), "Total": len(out.Names)}))
	for _, name := range out.Names {
		provider.PrintLine(call, provider.Display(name))
	}
	if out.Lost > 0 {
		provider.PrintLine(call, call.Printer.T("pdftk.text.lost", fields{"Total": out.Lost}))
	}
	notice(call, out.Restricted)
	return contract.Outcome{Data: data}
}

func info(ctx context.Context, call provider.Call) contract.Outcome {
	c, err := client.New(ctx, call, manifest)
	if err != nil {
		return failure(call, err)
	}
	r, err := c.Info(call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("pdftk.text.info", fields{"Pages": len(r.Pages), "Bookmarks": len(r.Bookmarks)}))
	for _, e := range r.Info {
		provider.PrintLine(call, provider.Display(e.Key)+": "+provider.Display(e.Value))
	}
	for _, b := range r.Bookmarks {
		provider.PrintLine(call, fmt.Sprintf("%d %d %s", b.Page, b.Level, provider.Display(b.Title)))
	}
	notice(call, r.Restricted)
	return contract.Outcome{Data: fields{
		"pages": len(r.Pages), "page_sizes": r.Pages, "info": list(r.Info), "info_count": len(r.Info), "bookmarks": list(r.Bookmarks),
		"bookmark_count": len(r.Bookmarks), "labels": list(r.Labels), "ids": list(r.IDs), "restricted_input": r.Restricted,
	}}
}

func formFields(ctx context.Context, call provider.Call) contract.Outcome {
	c, err := client.New(ctx, call, manifest)
	if err != nil {
		return failure(call, err)
	}
	form, err := c.Fields(call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("pdftk.text.fields", fields{"Total": len(form.Fields)}))
	filled := 0
	for _, f := range form.Fields {
		if f.Value != "" {
			filled++
		}
		provider.PrintLine(call, f.Type+" "+provider.Display(f.Name)+": "+provider.Display(f.Value))
	}
	notice(call, form.Restricted)
	return contract.Outcome{Data: fields{"fields": form.Fields, "count": len(form.Fields), "filled": filled, "restricted_input": form.Restricted}}
}

func annotations(ctx context.Context, call provider.Call) contract.Outcome {
	c, err := client.New(ctx, call, manifest)
	if err != nil {
		return failure(call, err)
	}
	found, restricted, err := c.Annotations(call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("pdftk.text.annotations", fields{"Total": len(found)}))
	links := 0
	for _, a := range found {
		if a.Type == "Link" {
			links++
		}
		provider.PrintLine(call, fmt.Sprintf("%d %s %s", a.Page, provider.Display(a.Type), provider.Display(a.URI)))
	}
	notice(call, restricted)
	return contract.Outcome{Data: fields{"annotations": found, "count": len(found), "links": links, "restricted_input": restricted}}
}
