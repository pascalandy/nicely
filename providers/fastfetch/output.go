package fastfetch

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// line keeps a printable text whole, and quotes one that could change the terminal.
func line(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}

// explained gives a reason to each module that found nothing and named none.
func explained(call provider.Call, facts []client.Fact) {
	for i, fact := range facts {
		if !fact.Detected && fact.Reason == "" {
			facts[i].Reason = call.Printer.T("fastfetch.text.no_value")
		}
	}
}

// absent prints the names of the modules that a text report leaves out, unless the report shows them.
func absent(call provider.Call, missing []client.Fact, shown bool) []client.Fact {
	explained(call, missing)
	if len(missing) > 0 && !shown {
		names := make([]string, len(missing))
		for i, fact := range missing {
			names[i] = line(fact.Module)
		}
		provider.PrintLine(call, call.Printer.T("fastfetch.text.missing", fields{"Modules": strings.Join(names, ", ")}))
	}
	return missing
}

// report prints facts, and returns them as data.
func report(call provider.Call, facts []client.Fact) fields {
	explained(call, facts)
	for _, fact := range facts {
		text := call.Printer.T("fastfetch.text.undetected", fields{"Module": line(fact.Module), "Reason": line(fact.Reason)})
		if fact.Detected {
			text = line(fact.Module) + ": " + string(fact.Value)
		}
		if fact.Milliseconds != nil {
			text += "  " + call.Printer.T("fastfetch.text.milliseconds", fields{"Time": call.Printer.Number(*fact.Milliseconds, 2)})
		}
		provider.PrintLine(call, text)
	}
	return fields{"facts": facts, "count": len(facts), "undetected": client.Undetected(facts)}
}

// drawn prints a text report, and returns it as data. A raw image is no text, so JSON carries it as base64.
func drawn(call provider.Call, text []byte) fields {
	provider.PrintLine(call, strings.TrimRight(string(text), "\n"))
	data := fields{"lines": strings.Count(string(text), "\n"), "bytes": len(text)}
	if utf8.Valid(text) {
		data["text"] = string(text)
	} else {
		data["text_base64"] = base64.StdEncoding.EncodeToString(text)
	}
	return data
}

func handleRun(ctx context.Context, call provider.Call) contract.Outcome {
	from, err := source(call)
	if err != nil {
		return mapError(call, err)
	}
	text, dryRun := call.Flags["text"] == "true", call.Flags["dry-run"] == "true"
	ran, err := newClient(call).Run(ctx, from, text, dryRun)
	if err != nil {
		return mapError(call, err)
	}
	data := fields{}
	switch {
	case dryRun:
		provider.PrintLine(call, call.Printer.T("fastfetch.text.run_plan"))
		for _, program := range ran.Programs {
			provider.PrintLine(call, provider.Display(program.Line()))
		}
		data["dry_run"] = true
		data["pending_checks"] = []provider.PendingCheck{{ID: "programs.run", Message: call.Printer.T("fastfetch.text.pending_programs")}}
	case text:
		data = drawn(call, ran.Text)
	default:
		data = report(call, ran.Facts)
	}
	data["programs"], data["program_count"] = ran.Programs, len(ran.Programs)
	return contract.Outcome{Data: data}
}

func handleCreate(ctx context.Context, call provider.Call) contract.Outcome {
	path, modules := call.Args[0], call.Args[1:]
	replace, dryRun := call.Flags["force"] == "true", call.Flags["dry-run"] == "true"
	created, err := newClient(call).CreateConfig(ctx, path, modules, replace, dryRun)
	if needsConfirmation(err) && !dryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, path)
		if !confirmed {
			return denied
		}
		created, err = newClient(call).CreateConfig(ctx, path, modules, true, dryRun)
	}
	if err != nil {
		return mapError(call, err)
	}
	data := fields{"output": path, "modules": created.Modules, "count": len(created.Modules)}
	names := fields{"Output": provider.Display(path), "Count": len(created.Modules)}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("fastfetch.text.create_plan", names))
		data["dry_run"], data["overwrite"] = true, created.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, created.Overwrite)
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("fastfetch.text.create_done", names))
	data["bytes_written"] = created.BytesWritten
	return contract.Outcome{Data: data}
}

func handleModules(ctx context.Context, call provider.Call) contract.Outcome {
	modules, err := newClient(call).Modules(ctx)
	if err != nil {
		return mapError(call, err)
	}
	for _, module := range modules {
		provider.PrintLine(call, module.Name+"  "+module.Kind+"  "+module.Description)
	}
	return contract.Outcome{Data: fields{"modules": modules, "count": len(modules)}}
}

func handleLogos(ctx context.Context, call provider.Call) contract.Outcome {
	logos, err := newClient(call).Logos(ctx)
	if err != nil {
		return mapError(call, err)
	}
	for _, logo := range logos {
		provider.PrintLine(call, strings.Join(append([]string{logo.Name}, logo.Aliases...), ", "))
	}
	return contract.Outcome{Data: fields{"logos": logos, "count": len(logos)}}
}

func handleArts(ctx context.Context, call provider.Call) contract.Outcome {
	arts, err := newClient(call).Arts(ctx, call.Args)
	if err != nil {
		return mapError(call, err)
	}
	lines := 0
	for _, art := range arts {
		provider.PrintLine(call, art.Name+":\n"+art.Text)
		lines += 1 + strings.Count(art.Text, "\n")
	}
	return contract.Outcome{Data: fields{"logos": arts, "count": len(arts), "lines": lines}}
}

// list makes the handler of an operation that only lists names.
func list(key string, read func(client.Client, context.Context) ([]string, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		names, err := read(newClient(call), ctx)
		if err != nil {
			return mapError(call, err)
		}
		for _, name := range names {
			provider.PrintLine(call, name)
		}
		return contract.Outcome{Data: fields{key: names, "count": len(names)}}
	}
}
