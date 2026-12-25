package sox

import (
	"context"
	"maps"

	"github.com/pascalandy/nicely/providers/sox/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(ctx, call)
	res, err := client.Client{Manifest: manifest}.Write(ctx, call, r)
	if err != nil {
		out := failure(call, err)
		if res.Published > 0 {
			out.Data = fields{"files": res.Published, "outputs": outputs(res.Files[:res.Published])}
		}
		return out
	}
	total, replaced := int64(0), 0
	for _, f := range res.Files {
		total += f.Bytes
		if f.Replaces {
			replaced++
		}
		say(call, r, res, f)
	}
	data := fields{"output": r.Output}
	switch {
	case res.Facts != nil:
		maps.Copy(data, res.Facts)
	case r.Verb == "record" && r.DryRun:
	default:
		maps.Copy(data, describe(res.Files[0].Sound))
		data["files"], data["outputs"], data["clipped_samples"], data["messages"] = len(res.Files), outputs(res.Files), res.Clipped, res.Warnings
		data["comments_kept"], data["same_audio"] = res.CommentsKept, res.SameAudio
		warn(call, res.Clipped, res.Warnings)
	}
	if !r.DryRun {
		data["bytes_written"] = total
		return contract.Outcome{Data: data}
	}
	pending := provider.PendingWrite(call.Printer, replaced > 0)
	if replaced > 0 && replaced < len(res.Files) {
		pending = append(pending, provider.PendingWrite(call.Printer, false)...)
	}
	if r.Verb == "record" {
		pending = append(pending, provider.PendingCheck{ID: "device.record", Message: call.Printer.T("sox.pending.device", nil)})
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, replaced > 0, pending
	return contract.Outcome{Data: data}
}

func outputs(files []client.File) []fields {
	list := make([]fields, len(files))
	for i, f := range files {
		list[i] = fields{"path": f.Path, "bytes": f.Bytes, "samples": f.Samples, "seconds": 0.0}
		if f.Rate > 0 {
			list[i]["seconds"] = f.Seconds()
		}
	}
	return list
}

func say(call provider.Call, r client.Request, res client.Result, f client.File) {
	id, state := "sox.text.file", "done"
	if r.DryRun {
		state = "plan"
	}
	data := fields{"Output": provider.Display(f.Path), "Size": call.Printer.Size(f.Bytes)}
	switch {
	case r.Verb == "record" && r.DryRun:
		id = "sox.text.record"
	case res.Facts == nil:
		id = "sox.text.audio"
		data["Seconds"], data["Rate"], data["Channels"] = f.Seconds(), f.Rate, f.Channels
	}
	provider.PrintLine(call, call.Printer.T(id+"."+state, data))
}

// warn shows what sox said about a file that it still made.
func warn(call provider.Call, clipped int64, warnings []string) {
	if clipped > 0 {
		provider.PrintLine(call, call.Printer.T("sox.text.clipped", fields{"Number": clipped}))
	}
	for _, text := range warnings {
		provider.PrintLine(call, call.Printer.T("sox.text.warning", fields{"Text": i18n.Clip(text)}))
	}
}
