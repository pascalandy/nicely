package imagemagick

import (
	"context"

	"github.com/pascalandy/nicely/providers/imagemagick/client"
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
		provider.PrintLine(call, call.Printer.T("imagemagick.text.image", fields{
			"Path": provider.Display(d.Path), "Format": d.Format, "Width": d.Width, "Height": d.Height, "Frames": d.Frames,
			"Depth": d.Depth, "Colors": d.Colors, "Size": call.Printer.Size(d.Bytes),
		}))
	}
	data := describe(all[0].Image, all[0].Frames)
	data["files"], data["bytes"], data["images"] = len(all), all[0].Bytes, images
	return contract.Outcome{Data: data}
}

func compare(ctx context.Context, call provider.Call) contract.Outcome {
	metric := metricOf(call)
	res, err := client.Client{Manifest: manifest}.Compare(ctx, call, call.Args, metric, call.Flags["fuzz"])
	if err != nil {
		return failure(call, err)
	}
	data := fields{"metric": metric, "identical": res.Identical}
	text := "imagemagick.text.identical"
	if !res.Endless {
		data["total"], data["normalized"] = res.Total, res.Normalized
	}
	if !res.Identical {
		text = "imagemagick.text.different"
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Metric": metric, "Total": res.Total, "Normalized": res.Normalized}))
	return contract.Outcome{Data: data}
}

func metricOf(call provider.Call) string {
	if metric := call.Flags["metric"]; metric != "" {
		return metric
	}
	return "RMSE"
}

func find(ctx context.Context, call provider.Call) contract.Outcome {
	metric := metricOf(call)
	at, err := client.Client{Manifest: manifest}.Find(ctx, call, call.Args, metric)
	if err != nil {
		return failure(call, err)
	}
	data := fields{"metric": metric, "found": at.Inside, "exact": at.Identical, "width": at.Width, "height": at.Height}
	text := "imagemagick.text.nowhere"
	switch {
	case at.Identical:
		text = "imagemagick.text.found"
	case at.Inside:
		text = "imagemagick.text.closest"
	}
	if at.Inside {
		data["x"], data["y"], data["total"], data["normalized"] = at.X, at.Y, at.Total, at.Normalized
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"X": at.X, "Y": at.Y, "Width": at.Width, "Height": at.Height, "Metric": metric, "Normalized": at.Normalized}))
	return contract.Outcome{Data: data}
}

func benchmark(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := client.Client{Manifest: manifest}.Benchmark(ctx, call, call.Args[0], call.Flags)
	if err != nil {
		return failure(call, err)
	}
	best := res.Speeds[0]
	speeds := make([]fields, len(res.Speeds))
	for i, s := range res.Speeds {
		speeds[i] = fields{"threads": s.Threads, "iterations_per_second": s.PerSecond, "elapsed_seconds": s.Elapsed}
		if s.PerSecond > best.PerSecond {
			best = s
		}
		provider.PrintLine(call, call.Printer.T("imagemagick.text.benchmark", fields{"Threads": s.Threads, "Iterations": res.Iterations, "Seconds": s.Elapsed, "PerSecond": s.PerSecond}))
	}
	return contract.Outcome{Data: fields{
		"iterations": res.Iterations, "width": res.Width, "height": res.Height, "speeds": speeds,
		"best_threads": best.Threads, "iterations_per_second": best.PerSecond,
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
		text := "imagemagick.text.entry"
		if e.Detail == "" {
			text = "imagemagick.text.name"
		}
		provider.PrintLine(call, call.Printer.T(text, fields{"Name": i18n.Clip(e.Name), "Detail": i18n.Clip(e.Detail)}))
	}
	return contract.Outcome{Data: fields{"kind": call.Args[0], "count": len(all), "entries": entries}}
}
