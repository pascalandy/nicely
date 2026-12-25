package sox

import (
	"context"

	"github.com/pascalandy/nicely/providers/sox/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func inspect(ctx context.Context, call provider.Call) contract.Outcome {
	all, err := client.Client{Manifest: manifest}.Inspect(ctx, call, request(ctx, call))
	if err != nil {
		return failure(call, err)
	}
	sounds, seconds := make([]fields, len(all)), 0.0
	for i, d := range all {
		sounds[i] = describe(d.Sound)
		sounds[i]["path"], sounds[i]["bytes"], sounds[i]["damaged"], sounds[i]["length_verified"] = d.Path, d.Bytes, d.Damaged, d.LengthVerified
		seconds += d.Seconds()
		provider.PrintLine(call, call.Printer.T("sox.text.sound", fields{
			"Path": provider.Display(d.Path), "Encoding": i18n.Clip(d.Encoding), "Rate": d.Rate, "Channels": d.Channels, "Seconds": d.Seconds(), "Size": call.Printer.Size(d.Bytes),
		}))
		if d.Damaged {
			provider.PrintLine(call, call.Printer.T("sox.text.damaged", nil))
		}
	}
	data := describe(all[0].Sound)
	data["files"], data["total_seconds"], data["sounds"] = len(all), client.Round(seconds), sounds
	data["bytes"], data["damaged"], data["length_verified"] = all[0].Bytes, all[0].Damaged, all[0].LengthVerified
	return contract.Outcome{Data: data}
}

// loudness holds the EBU R 128 values that sox adds on request.
var loudness = map[string]string{"ebur128_integrated": "integrated_lufs", "ebur128_momentary": "momentary_lufs", "ebur128_short_term": "short_term_lufs"}

func stats(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := client.Client{Manifest: manifest}.Stats(ctx, call, request(ctx, call))
	if err != nil {
		return failure(call, err)
	}
	data := describe(res.Sound)
	data["path"], data["damaged"], data["amplitude"], data["overall"], data["per_channel"] = call.Args[0], res.Damaged, res.Amplitude, res.Overall, res.Channels
	provider.PrintLine(call, call.Printer.T("sox.text.stats", fields{"Path": provider.Display(call.Args[0]), "Seconds": res.Seconds(), "Peak": res.Peak, "RMS": res.RMS}))
	if v, ok := res.Amplitude["rough_frequency"].(float64); ok && v >= 0 {
		data["rough_frequency"] = v
	} else {
		// Silence has no frequency, and sox gives a number below zero for it.
		delete(res.Amplitude, "rough_frequency")
	}
	for name, own := range loudness {
		// A sound under the gate has no loudness, and JSON has no number for it.
		if v, ok := res.Amplitude[name].(float64); ok {
			data[own] = client.Round(v)
			if own == "integrated_lufs" {
				provider.PrintLine(call, call.Printer.T("sox.text.loudness", fields{"Loudness": client.Round(v)}))
			}
		}
	}
	return contract.Outcome{Data: data}
}

func play(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := client.Client{Manifest: manifest}.Play(ctx, call, request(ctx, call))
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("sox.text.played", fields{"Files": res.Files, "Seconds": res.Seconds}))
	warn(call, res.Clipped, res.Warnings)
	return contract.Outcome{Data: fields{"files": res.Files, "input_seconds": res.Seconds, "clipped_samples": res.Clipped, "messages": res.Warnings}}
}

func list(ctx context.Context, call provider.Call) contract.Outcome {
	name := ""
	if len(call.Args) > 1 {
		name = call.Args[1]
	}
	all, err := client.Client{Manifest: manifest}.List(ctx, call, call.Args[0], name)
	if err != nil {
		return failure(call, err)
	}
	entries := make([]fields, len(all))
	for i, e := range all {
		entries[i] = fields{"name": e.Name, "detail": e.Detail, "usable": e.Usable}
		if call.Args[0] == "formats" {
			entries[i]["reads"], entries[i]["writes"] = e.Reads, e.Writes
			if name != "" {
				entries[i]["aliases"], entries[i]["encodings"] = append([]string{}, e.Aliases...), append([]string{}, e.Encodings...)
			}
		} else if name != "" {
			entries[i]["help"] = e.Help
		}
		provider.PrintLine(call, call.Printer.T("sox.text.entry", fields{"Name": e.Name, "Detail": i18n.Clip(e.Detail)}))
		if name != "" && e.Help != "" {
			provider.PrintLine(call, e.Help)
		}
	}
	return contract.Outcome{Data: fields{"kind": call.Args[0], "count": len(all), "entries": entries}}
}
