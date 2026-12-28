package rsgain

import (
	"context"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/rsgain/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type change func(context.Context, provider.Call, client.Request) (client.Change, error)

// confirmed runs a change, and runs it once more when the user allows the replacement in a terminal.
func confirmed(ctx context.Context, call provider.Call, r client.Request, run change) (client.Change, *contract.Outcome) {
	r.Inputs, r.Output = call.Args, call.Flags["output"]
	r.Force, r.DryRun = call.Flags["force"] == "true", call.Flags["dry-run"] == "true"
	if _, set := call.Flags["output"]; set && r.Output == "" {
		out := mapError(call, &client.UsageError{Hint: "output", Detail: "the output path is empty"})
		return client.Change{}, &out
	}
	result, err := run(ctx, call, r)
	var overwrite *client.OverwriteError
	if errors.As(err, &overwrite) && !r.DryRun && !r.Force {
		target := overwrite.Path
		if r.Output == "" {
			target = strings.Join(r.Inputs, ", ")
		}
		allowed, denied := provider.ConfirmOverwrite(ctx, call, target)
		if !allowed {
			return result, &denied
		}
		r.Force = true
		result, err = run(ctx, call, r)
	}
	if err != nil {
		out := mapError(call, err)
		return result, &out
	}
	if result.Stopped && len(result.Files) == 0 {
		return result, &contract.Outcome{}
	}
	return result, nil
}

// written adds the keys of one written file, and prints what the user must know about it.
func written(call provider.Call, data fields, w client.Written, note string) {
	data["output"], data["bytes_written"] = w.Output, w.Bytes
	data["ape_gain_left"], data["opus_header_gain_db"] = w.APEGain, w.HeaderGain
	if w.APEGain {
		say(call, "ape_left", fields{"Output": provider.DisplayPath(w.Output)})
	}
	if w.HeaderGain != 0 {
		say(call, note, fields{"Gain": number(w.HeaderGain, 2)})
	}
}

func handleTag(ctx context.Context, call provider.Call) contract.Outcome {
	o, err := options(call, false)
	if err != nil {
		return mapError(call, err)
	}
	result, failed := confirmed(ctx, call, client.Request{Options: o}, tool.Tag)
	if failed != nil {
		return *failed
	}
	w := result.Files[0]
	if call.Flags["dry-run"] == "true" {
		say(call, "planned_tag", fields{"Input": provider.DisplayPath(w.Input), "Output": provider.DisplayPath(w.Output)})
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": w.Input, "output": w.Output, "overwrite": w.Overwrite, "target_lufs": o.Loudness,
			"pending_checks": provider.PendingWrite(call.Printer, w.Overwrite),
		}}
	}
	data := measured(call, w.Input, w.Level)
	data["target_lufs"] = o.Loudness
	say(call, "tagged", fields{"Output": provider.DisplayPath(w.Output)})
	written(call, data, w, "header_cleared")
	return contract.Outcome{Data: data}
}

func handleUntag(ctx context.Context, call provider.Call) contract.Outcome {
	result, failed := confirmed(ctx, call, client.Request{}, tool.Untag)
	if failed != nil {
		return *failed
	}
	w := result.Files[0]
	shown := fields{"Input": provider.DisplayPath(w.Input), "Output": provider.DisplayPath(w.Output), "Total": w.Removed}
	if call.Flags["dry-run"] == "true" {
		say(call, "planned_untag", shown)
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": w.Input, "output": w.Output, "overwrite": w.Overwrite, "present": w.Removed,
			"pending_checks": provider.PendingWrite(call.Printer, w.Overwrite),
		}}
	}
	data := fields{"input": w.Input, "removed": w.Removed}
	say(call, "untagged", shown)
	written(call, data, w, "header_left")
	return contract.Outcome{Data: data}
}

func handleAlbumTag(ctx context.Context, call provider.Call) contract.Outcome {
	o, err := options(call, true)
	if err != nil {
		return mapError(call, err)
	}
	result, failed := confirmed(ctx, call, client.Request{Options: o}, tool.Tag)
	if failed != nil {
		return *failed
	}
	if call.Flags["dry-run"] == "true" {
		items := make([]contract.Item, len(result.Files))
		for i, w := range result.Files {
			say(call, "planned_tag", fields{"Input": provider.DisplayPath(w.Input), "Output": provider.DisplayPath(w.Output)})
			items[i].Data = fields{"input": w.Input}
		}
		return contract.Outcome{Results: items, Data: fields{
			"dry_run": true, "inputs": call.Args, "overwrite": true, "target_lufs": o.Loudness,
			"pending_checks": provider.PendingWrite(call.Printer, true),
		}}
	}
	var out contract.Outcome
	for _, w := range result.Files {
		data := measured(call, w.Input, w.Level)
		written(call, data, w, "header_cleared")
		out.Results = append(out.Results, contract.Item{Data: data})
	}
	out.Data = albumKeys(call, len(result.Files), o, result.Album)
	if result.Failed != nil {
		item := contract.Item{Data: fields{"input": call.Args[len(result.Files)]}, Errors: mapError(call, result.Failed).Errors}
		out.Results = append(out.Results, item)
		out.Errors = provider.Fail(call, contract.Runtime, "rsgain.error.album_partial", "rsgain.hint.album_partial",
			fields{"Done": len(result.Files), "Total": len(call.Args)}).Errors
		return out
	}
	return out
}
