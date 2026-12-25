package graphicsmagick

import (
	"context"

	"github.com/pascalandy/nicely/providers/graphicsmagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func identify(ctx context.Context, call provider.Call) contract.Outcome {
	all, err := client.Client{Manifest: manifest}.Identify(ctx, call, call.Args)
	if err != nil {
		return failure(call, err)
	}
	images := make([]fields, len(all))
	for i, d := range all {
		images[i] = describe(d.Image, d.Frames)
		images[i]["path"], images[i]["bytes"] = d.Path, d.Bytes
		provider.PrintLine(call, call.Printer.T("graphicsmagick.text.image", fields{
			"Path": provider.Display(d.Path), "Format": d.Format, "Width": d.Width, "Height": d.Height, "Frames": d.Frames,
			"Depth": d.Depth, "Colors": d.Colors, "Size": call.Printer.Size(d.Bytes),
		}))
	}
	data := describe(all[0].Image, all[0].Frames)
	data["files"], data["bytes"], data["images"] = len(all), all[0].Bytes, images
	return contract.Outcome{Data: data}
}

func compare(ctx context.Context, call provider.Call) contract.Outcome {
	metric := call.Flags["metric"]
	if metric == "" {
		metric = "MSE"
	}
	res, err := client.Client{Manifest: manifest}.Compare(ctx, call, call.Args, metric, call.Flags["maximum-error"])
	if err != nil {
		return failure(call, err)
	}
	data := fields{"metric": metric, "identical": res.Identical, "within_limit": res.Within, "channels": res.Channels}
	text := "graphicsmagick.text.identical"
	if !res.Endless {
		data["total"] = res.Total
	}
	if !res.Identical {
		text = "graphicsmagick.text.different"
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Metric": metric, "Total": res.Total}))
	if !res.Within {
		provider.PrintLine(call, call.Printer.T("graphicsmagick.text.over", nil))
	}
	return contract.Outcome{Data: data}
}

func benchmark(ctx context.Context, call provider.Call) contract.Outcome {
	speed, err := client.Client{Manifest: manifest}.Benchmark(ctx, call, call.Args[0], call.Flags)
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("graphicsmagick.text.benchmark", fields{"Iterations": speed.Iterations, "Seconds": speed.Elapsed, "PerSecond": speed.PerSecond}))
	return contract.Outcome{Data: fields{
		"iterations": speed.Iterations, "threads": speed.Threads, "user_seconds": speed.User, "elapsed_seconds": speed.Elapsed,
		"iterations_per_second": speed.PerSecond, "width": speed.Width, "height": speed.Height,
		"full_duration": speed.FullDuration,
	}}
}

func timing(ctx context.Context, call provider.Call) contract.Outcome {
	speed, err := client.Client{Manifest: manifest}.Time(ctx, call, call.Args[0], call.Flags)
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("graphicsmagick.text.time", fields{"User": speed.User, "System": speed.System, "Elapsed": speed.Elapsed}))
	return contract.Outcome{Data: fields{
		"user_seconds": speed.User, "system_seconds": speed.System, "elapsed_seconds": speed.Elapsed, "width": speed.Width, "height": speed.Height,
	}}
}

func list(ctx context.Context, call provider.Call) contract.Outcome {
	all, err := client.Client{Manifest: manifest}.List(ctx, call, call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	entries := make([]fields, len(all))
	for i, e := range all {
		entries[i] = fields{"name": e.Name, "detail": e.Detail}
		provider.PrintLine(call, call.Printer.T("graphicsmagick.text.entry", fields{"Name": i18n.Clip(e.Name), "Detail": i18n.Clip(e.Detail)}))
	}
	return contract.Outcome{Data: fields{"kind": call.Args[0], "count": len(all), "entries": entries}}
}
