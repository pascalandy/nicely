package watson

import (
	"context"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func handleStart(ctx context.Context, call provider.Call) contract.Outcome {
	b := client.Begin{Project: argAt(call, 0), Tags: call.Lists["tag"], At: call.Flags["at"], NoGap: on(call, "no-gap")}
	return begin(ctx, call, b, tool.Start)
}

func handleRestart(ctx context.Context, call provider.Call) contract.Outcome {
	b := client.Begin{ID: argAt(call, 0), Stop: on(call, "stop"), At: call.Flags["at"], NoGap: on(call, "no-gap")}
	return begin(ctx, call, b, tool.Restart)
}

func begin(ctx context.Context, call provider.Call, b client.Begin, start func(context.Context, provider.Call, client.Write, client.Begin) (client.Changed, error)) contract.Outcome {
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return start(ctx, call, w, b) })
	if refused != nil {
		return *refused
	}
	data := fields{"timer": result.Timer, "start_epoch": result.Timer.From, "tag_count": len(result.Timer.Tags), "stopped": result.Frame != nil}
	if result.Frame != nil {
		data["frame"] = result.Frame
		printFrame(call, *result.Frame)
	}
	printTimer(call, "watson.text.running", *result.Timer)
	return finish(call, result, data)
}

func handleStop(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return tool.Stop(ctx, call, w, call.Flags["at"]) })
	return framed(call, result, refused)
}

func handleAdd(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) {
		return tool.Add(ctx, call, w, argAt(call, 0), call.Lists["tag"], call.Flags["from"], call.Flags["to"])
	})
	return framed(call, result, refused)
}

func handleRemove(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return tool.Remove(ctx, call, w, argAt(call, 0)) })
	return framed(call, result, refused)
}

// framed answers with the one frame that the call added or removed.
func framed(call provider.Call, result client.Changed, refused *contract.Outcome) contract.Outcome {
	if refused != nil {
		return *refused
	}
	f := *result.Frame
	printFrame(call, f)
	return finish(call, result, fields{
		"frame": f, "start_epoch": f.From, "stop_epoch": f.To, "seconds": f.Seconds, "tag_count": len(f.Tags),
	})
}

func handleCancel(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return tool.Cancel(ctx, call, w) })
	if refused != nil {
		return *refused
	}
	printTimer(call, "watson.text.canceled", *result.Dropped)
	return finish(call, result, fields{"timer": result.Dropped, "start_epoch": result.Dropped.From, "running": false})
}

func handleRename(ctx context.Context, call provider.Call) contract.Outcome {
	kind, old, name := argAt(call, 0), argAt(call, 1), argAt(call, 2)
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return tool.Rename(ctx, call, w, kind, old, name) })
	if refused != nil {
		return *refused
	}
	provider.PrintLine(call, call.Printer.T("watson.text.renamed", fields{"Old": provider.Display(old), "New": provider.Display(name), "Number": result.Touched}))
	return finish(call, result, fields{"type": kind, "old": old, "new": name, "renamed_count": result.Touched})
}

func handleMerge(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call, 0)
	result, refused := change(ctx, call, func(w client.Write) (client.Changed, error) { return tool.Merge(ctx, call, w, input) })
	if refused != nil {
		return *refused
	}
	provider.PrintLine(call, call.Printer.T("watson.text.merged", fields{"Number": result.Touched, "Total": result.Frames}))
	return finish(call, result, fields{"input": input, "merged_count": result.Touched})
}
