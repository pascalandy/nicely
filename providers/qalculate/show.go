package qalculate

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/qalculate/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// describe adds the keys that each evaluated expression shares.
func describe(data fields, a client.Answer) fields {
	data["approximate"] = a.Approximate
	if a.Reading != "" {
		data["reading"] = a.Reading
	}
	if a.Number != nil {
		data["number"] = *a.Number
	}
	return data
}

// notices turns the messages of qalc into warnings. A line of 0 stands for a single expression.
func notices(call provider.Call, a client.Answer, line int) []contract.Problem {
	var found []contract.Problem
	suffix := ""
	if line > 0 {
		suffix = "_line"
	}
	for _, text := range a.Warnings {
		found = append(found, provider.Fail(call, client.CodeNotice, "qalculate.warning.notice"+suffix, "qalculate.hint.notice",
			fields{"Detail": i18n.Clip(text), "Line": line}).Errors...)
	}
	return found
}

func oldRates(call provider.Call, days int) []contract.Problem {
	if days == 0 {
		return nil
	}
	return provider.Fail(call, client.CodeOldRates, "qalculate.warning.old_rates", "qalculate.hint.old_rates", fields{"Days": days}).Errors
}

func answered(call provider.Call, data fields, a client.Answer) contract.Outcome {
	return contract.Outcome{Data: describe(data, a), Warnings: append(notices(call, a, 0), oldRates(call, a.RatesAge)...)}
}

func handleCalculate(ctx context.Context, call provider.Call) contract.Outcome {
	expression := argAt(call.Args, 0)
	a, err := qalc.Calculate(ctx, call, expression, options(call))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, a.Result)
	return answered(call, fields{"expression": expression, "result": a.Result}, a)
}

func handleLatex(ctx context.Context, call provider.Call) contract.Outcome {
	expression := argAt(call.Args, 0)
	a, err := qalc.Latex(ctx, call, expression, options(call))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, a.Result)
	return answered(call, fields{"expression": expression, "latex": a.Result}, a)
}

func handleBases(ctx context.Context, call provider.Call) contract.Outcome {
	expression := argAt(call.Args, 0)
	f, err := qalc.Bases(ctx, call, expression, options(call))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("qalculate.text.bases", fields{
		"Binary": f.Binary, "Octal": f.Octal, "Decimal": f.Decimal, "Hexadecimal": f.Hexadecimal,
	}))
	return answered(call, fields{
		"expression": expression, "binary": f.Binary, "octal": f.Octal, "decimal": f.Decimal, "hexadecimal": f.Hexadecimal,
	}, f.Answer)
}

func handleRun(ctx context.Context, call provider.Call) contract.Outcome {
	script := argAt(call.Args, 0)
	steps, err := qalc.Run(ctx, call, script, options(call))
	if err != nil {
		return mapError(call, err)
	}
	items := make([]fields, 0, len(steps))
	var warnings []contract.Problem
	data := fields{"script": script, "line_count": len(steps)}
	results, days := 0, 0
	for _, step := range steps {
		if step.Result != "" {
			results++
			delete(data, "last_number")
			if step.Number != nil {
				data["last_number"] = *step.Number
			}
			provider.PrintLine(call, step.Result)
		}
		items = append(items, describe(fields{"line": step.Line, "input": step.Input, "result": step.Result}, step.Answer))
		warnings = append(warnings, notices(call, step.Answer, step.Line)...)
		days = max(days, step.RatesAge)
	}
	data["result_count"], data["lines"] = results, items
	return contract.Outcome{Data: data, Warnings: append(warnings, oldRates(call, days)...)}
}

func listing(list string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		found, err := qalc.List(ctx, call, list, argAt(call.Args, 0))
		if err != nil {
			return mapError(call, err)
		}
		if len(found) == 0 {
			provider.PrintLine(call, call.Printer.T("qalculate.text.nothing"))
		}
		items := make([]fields, 0, len(found))
		for _, item := range found {
			entry, line := fields{"names": item.Names}, strings.Join(item.Names, " / ")
			if item.Title != "" {
				entry["title"] = item.Title
				line += ": " + item.Title
			}
			items = append(items, entry)
			provider.PrintLine(call, line)
		}
		return contract.Outcome{Data: fields{"count": len(items), "items": items}}
	}
}

func handleInfo(ctx context.Context, call provider.Call) contract.Outcome {
	name := argAt(call.Args, 0)
	entries, err := qalc.Info(ctx, call, name)
	if err != nil {
		return mapError(call, err)
	}
	items := make([]fields, 0, len(entries))
	for _, entry := range entries {
		item, line := fields{"kind": entry.Kind, "text": entry.Text}, entry.Kind
		if entry.Title != "" {
			item["title"] = entry.Title
			line += ": " + entry.Title
		}
		items = append(items, item)
		provider.PrintLine(call, line)
		provider.PrintLine(call, entry.Text)
	}
	return contract.Outcome{Data: fields{"name": name, "count": len(items), "entries": items}}
}
