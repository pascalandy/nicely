package hunspell

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/hunspell/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// confirmed runs a write, and runs it once more when the user allows the overwrite in a terminal.
func confirmed[T any](ctx context.Context, call provider.Call, path string, write func(client.WriteRequest) (T, error)) (T, *contract.Outcome) {
	w := client.WriteRequest{Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true"}
	result, err := write(w)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !w.DryRun && !w.Force {
		allowed, denied := provider.ConfirmOverwrite(ctx, call, path)
		if !allowed {
			return result, &denied
		}
		w.Force = true
		result, err = write(w)
	}
	if err != nil {
		out := mapError(call, err)
		return result, &out
	}
	return result, nil
}

func handleFix(ctx context.Context, call provider.Call) contract.Outcome {
	input, output := argAt(call.Args, 0), argAt(call.Args, 1)
	result, refused := confirmed(ctx, call, output, func(w client.WriteRequest) (client.Fixed, error) {
		return hunspell.Fix(ctx, call, input, output, options(call), w)
	})
	if refused != nil {
		return *refused
	}
	data := fields{"input": input, "output": output}
	shown := fields{"Input": provider.Display(input), "Output": provider.Display(output), "Total": len(result.Replacements)}
	if call.Flags["dry-run"] == "true" {
		data["dry_run"], data["overwrite"] = true, result.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
		provider.PrintLine(call, call.Printer.T("hunspell.text.fix_planned", shown))
		return answer(call, data, false)
	}
	replacements := make([]fields, 0, len(result.Replacements))
	for _, r := range result.Replacements {
		replacements = append(replacements, fields{"line": r.Line, "from": r.From, "to": r.To})
		provider.PrintLine(call, call.Printer.T("hunspell.text.miss", fields{"Line": r.Line, "Word": r.From, "Suggestions": r.To}))
	}
	data["bytes_written"], data["replacement_count"], data["replacements"] = result.Bytes, len(replacements), replacements
	provider.PrintLine(call, call.Printer.T("hunspell.text.fixed", shown))
	return answer(call, data, result.Lost)
}

func handleLearn(ctx context.Context, call provider.Call) contract.Outcome {
	personal := argAt(call.Args, 0)
	var words []string
	if len(call.Args) > 1 {
		words = call.Args[1:]
	}
	result, refused := confirmed(ctx, call, personal, func(w client.WriteRequest) (client.Learned, error) {
		return hunspell.Learn(ctx, call, personal, words, options(call), w)
	})
	if refused != nil {
		return *refused
	}
	data := fields{
		"personal": personal, "added": result.Added, "added_count": len(result.Added),
		"already_known": result.Known, "already_known_count": len(result.Known),
	}
	shown := fields{"Personal": provider.Display(personal), "Total": len(result.Added)}
	line := "hunspell.text.learned"
	if call.Flags["dry-run"] == "true" {
		line = "hunspell.text.learn_planned"
		data["dry_run"], data["overwrite"] = true, result.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
	} else {
		data["bytes_written"] = result.Bytes
	}
	provider.PrintLine(call, call.Printer.T(line, shown))
	return answer(call, data, false)
}
