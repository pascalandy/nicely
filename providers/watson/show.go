package watson

import (
	"context"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func length(seconds int64) string { return (time.Duration(seconds) * time.Second).String() }

func labels(project string, tags []string) string {
	name := provider.Display(project)
	if len(tags) > 0 {
		name += " [" + provider.Display(strings.Join(tags, ", ")) + "]"
	}
	return name
}

func printTimer(call provider.Call, text string, t client.Timer) {
	provider.PrintLine(call, call.Printer.T(text, fields{"Name": labels(t.Project, t.Tags), "Start": t.Start, "Length": length(t.Seconds)}))
}

func printFrame(call provider.Call, f client.Frame) {
	provider.PrintLine(call, call.Printer.T("watson.text.frame", fields{
		"ID": f.ID, "Name": labels(f.Project, f.Tags), "Start": f.Start, "Stop": f.Stop, "Length": length(f.Seconds),
	}))
}

func handleStatus(ctx context.Context, call provider.Call) contract.Outcome {
	timer, err := tool.Status(ctx, call, call.Flags["data"])
	if err != nil {
		return failure(call, err)
	}
	if timer == nil {
		provider.PrintLine(call, call.Printer.T("watson.text.idle"))
		return contract.Outcome{Data: fields{"running": false}}
	}
	printTimer(call, "watson.text.running", *timer)
	return contract.Outcome{Data: fields{"running": true, "timer": timer, "start_epoch": timer.From, "tag_count": len(timer.Tags)}}
}

type lister func(context.Context, provider.Call, string) ([]string, error)

func names(kind string) lister {
	return func(ctx context.Context, call provider.Call, data string) ([]string, error) {
		return tool.Names(ctx, call, data, kind)
	}
}

func listing(key string, list lister) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		found, err := list(ctx, call, call.Flags["data"])
		if err != nil {
			return failure(call, err)
		}
		for _, item := range found {
			provider.PrintLine(call, provider.Display(item))
		}
		if len(found) == 0 {
			provider.PrintLine(call, call.Printer.T("watson.text.nothing"))
		}
		return contract.Outcome{Data: fields{"count": len(found), key: found}}
	}
}

func query(call provider.Call) client.Query {
	return client.Query{
		Data: call.Flags["data"], From: call.Flags["from"], To: call.Flags["to"], Period: call.Flags["period"],
		Projects: call.Lists["project"], Tags: call.Lists["tag"], IgnoreProjects: call.Lists["ignore-project"], IgnoreTags: call.Lists["ignore-tag"],
		Current: on(call, "current"), CSV: on(call, "csv"),
	}
}

// table adds the CSV form of Watson. It reports whether the text is printed already.
func table(call provider.Call, data fields, text string) bool {
	if !on(call, "csv") {
		return false
	}
	data["csv"], data["csv_bytes"] = text, len(text)
	provider.PrintLine(call, strings.TrimSuffix(text, "\n"))
	return true
}

func handleLog(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := tool.Log(ctx, call, query(call))
	if err != nil {
		return failure(call, err)
	}
	data := fields{"count": len(found.Frames), "seconds": found.Seconds, "frames": found.Frames}
	if !table(call, data, found.CSV) {
		for _, f := range found.Frames {
			printFrame(call, f)
		}
		provider.PrintLine(call, call.Printer.T("watson.text.total", fields{"Length": length(found.Seconds)}))
	}
	return contract.Outcome{Data: data}
}

func printProjects(call provider.Call, projects []client.Project) {
	for _, p := range projects {
		provider.PrintLine(call, "  "+provider.Display(p.Name)+": "+length(p.Seconds))
		for _, t := range p.Tags {
			provider.PrintLine(call, "    ["+provider.Display(t.Name)+"] "+length(t.Seconds))
		}
	}
}

func handleReport(ctx context.Context, call provider.Call) contract.Outcome {
	r, text, err := tool.Report(ctx, call, query(call))
	if err != nil {
		return failure(call, err)
	}
	data := fields{"from": r.From, "to": r.To, "seconds": r.Seconds, "count": len(r.Projects), "projects": r.Projects}
	if !table(call, data, text) {
		provider.PrintLine(call, call.Printer.T("watson.text.range", fields{"From": r.From, "To": r.To}))
		printProjects(call, r.Projects)
		provider.PrintLine(call, call.Printer.T("watson.text.total", fields{"Length": length(r.Seconds)}))
	}
	return contract.Outcome{Data: data}
}

func handleAggregate(ctx context.Context, call provider.Call) contract.Outcome {
	list, text, err := tool.Aggregate(ctx, call, query(call))
	if err != nil {
		return failure(call, err)
	}
	total, days := int64(0), make([]fields, 0, len(list))
	for _, r := range list {
		total += r.Seconds
		days = append(days, fields{"date": r.From, "seconds": r.Seconds, "projects": r.Projects})
	}
	data := fields{"count": len(days), "seconds": total, "days": days}
	if !table(call, data, text) {
		for _, r := range list {
			provider.PrintLine(call, r.From+": "+length(r.Seconds))
			printProjects(call, r.Projects)
		}
		provider.PrintLine(call, call.Printer.T("watson.text.total", fields{"Length": length(total)}))
	}
	return contract.Outcome{Data: data}
}
