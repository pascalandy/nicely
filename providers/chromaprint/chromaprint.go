// Package chromaprint makes acoustic fingerprints of local audio with fpcalc of Chromaprint.
package chromaprint

import (
	"context"
	"embed"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/chromaprint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the chromaprint commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"chromaprint fingerprint": fingerprint, "chromaprint chunks": chunks,
}}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var usage *client.UsageError
	var unreadable *client.UnreadableError
	var short *client.TooShortError
	var damaged *client.DamagedError
	refuse := func(code contract.Code, id, path string) contract.Outcome {
		return provider.Fail(call, code, "chromaprint.error."+id, "chromaprint.hint."+id, fields{"Path": provider.Display(path)})
	}
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "chromaprint.error.usage", "chromaprint.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	case errors.As(err, &unreadable):
		return refuse(client.CodeUnreadable, "unreadable", unreadable.Path)
	case errors.As(err, &short):
		return refuse(client.CodeTooShort, "short", short.Path)
	case errors.As(err, &damaged):
		return refuse(client.CodeDamaged, "damaged", damaged.Path)
	}
	return provider.Fail(call, contract.Runtime, "chromaprint.error.runtime", "chromaprint.hint.runtime", nil)
}

func options(call provider.Call) (client.Options, error) {
	f := call.Flags
	on := func(name string) bool { return f[name] == "true" }
	o := client.Options{
		Length: client.DefaultLength, Algorithm: client.DefaultAlgorithm, Format: f["format"],
		Raw: on("raw"), Signed: on("signed"), Overlap: on("overlap"), Clock: on("clock"), AllowDamaged: on("allow-damaged"),
	}
	for name, target := range map[string]*float64{"length": &o.Length, "chunk": &o.Chunk} {
		if text, given := f[name]; given {
			v, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return o, &client.UsageError{Hint: name, Detail: "not a number: " + text}
			}
			*target = v
		}
	}
	for name, target := range map[string]*int{"algorithm": &o.Algorithm, "rate": &o.Rate, "channels": &o.Channels} {
		if text, given := f[name]; given {
			v, err := strconv.Atoi(text)
			if err != nil || v < 1 {
				return o, &client.UsageError{Hint: name, Detail: "not a positive whole number: " + text}
			}
			*target = v
		}
	}
	return o, nil
}

// prepare reads the options, and checks every input before the first one is read.
func prepare(ctx context.Context, call provider.Call, split bool) (client.Options, error) {
	o, err := options(call)
	o.Split = split
	if err == nil {
		err = tool.Prepare(ctx, call, call.Args, o)
	}
	return o, err
}

func round(v float64, digits int) float64 {
	scale := math.Pow10(digits)
	return math.Round(v*scale) / scale
}

// describe gives the keys that tell how much of the audio fpcalc read, and prints a line for each limit.
func describe(call provider.Call, a client.Audio, o client.Options) fields {
	data := fields{"duration_seconds": nil, "analyzed_seconds": nil, "stopped_at_length": o.Length > 0 && a.Duration > o.Length, "damaged": a.Damaged, "length_checked": a.Checked}
	if a.Duration > 0 {
		data["duration_seconds"] = a.Duration
	}
	if a.Analyzed > 0 {
		analyzed := a.Analyzed
		if a.Duration > 0 && !a.Damaged {
			analyzed = min(analyzed, a.Duration)
		}
		data["analyzed_seconds"] = round(analyzed, 1)
	}
	if data["stopped_at_length"] == true {
		say(call, "stopped", fields{"Seconds": shown(o.Length)})
	}
	if a.Damaged {
		say(call, "damaged", nil)
	} else if !a.Checked {
		say(call, "unchecked", nil)
	}
	return data
}

func say(call provider.Call, id string, data fields) {
	provider.PrintLine(call, call.Printer.T("chromaprint.text."+id, data))
}

func shown(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// total sums the items of every fingerprint of an answer, and finds the bounds of the raw values.
type total struct {
	items     int
	low, high int64
}

// add writes one fingerprint in data, and prints it.
func (t *total) add(call provider.Call, p client.Print, data fields) {
	data["items"] = p.Items
	if p.Values == nil {
		data["fingerprint"] = p.Text
		provider.PrintLine(call, p.Text)
	} else {
		data["values"] = p.Values
		words := make([]string, len(p.Values))
		for i, v := range p.Values {
			words[i] = strconv.FormatInt(v, 10)
			if t.items == 0 && i == 0 {
				t.low, t.high = v, v
			}
			t.low, t.high = min(t.low, v), max(t.high, v)
		}
		provider.PrintLine(call, strings.Join(words, ","))
	}
	t.items += p.Items
}

func (t *total) write(data fields, o client.Options) {
	data["algorithm"], data["total_items"] = o.Algorithm, t.items
	if o.Raw {
		data["lowest_value"], data["highest_value"] = t.low, t.high
	}
}

func fingerprint(ctx context.Context, call provider.Call) contract.Outcome {
	o, err := prepare(ctx, call, false)
	if err != nil {
		return failure(call, err)
	}
	files := make([]client.Whole, len(call.Args))
	for i, input := range call.Args {
		if files[i], err = tool.Whole(ctx, call, input, o); err != nil {
			return failure(call, err)
		}
	}
	var t total
	items, damaged := make([]contract.Item, len(files)), 0
	for i, file := range files {
		say(call, "file", fields{"Path": provider.Display(call.Args[i]), "Seconds": shown(file.Duration)})
		data := describe(call, file.Audio, o)
		data["input"] = call.Args[i]
		t.add(call, file.Print, data)
		items[i].Data = data
		if file.Damaged {
			damaged++
		}
	}
	data := fields{"count": len(files), "damaged_count": damaged}
	t.write(data, o)
	return contract.Outcome{Data: data, Results: items}
}

func chunks(ctx context.Context, call provider.Call) contract.Outcome {
	o, err := prepare(ctx, call, true)
	if err != nil {
		return failure(call, err)
	}
	found, err := tool.Chunks(ctx, call, call.Args[0], o)
	if err != nil {
		return failure(call, err)
	}
	var t total
	parts := make([]fields, len(found.Parts))
	for i, part := range found.Parts {
		parts[i] = fields{"start_seconds": part.Start, "duration_seconds": part.Duration}
		line := fields{"Start": shown(part.Start), "Seconds": shown(part.Duration)}
		if o.Clock {
			parts[i]["unix_time"] = part.UnixTime
			line["Time"] = strconv.FormatFloat(part.UnixTime, 'f', 2, 64)
			say(call, "timed", line)
		} else {
			say(call, "chunk", line)
		}
		t.add(call, part.Print, parts[i])
	}
	data := describe(call, found.Audio, o)
	last := found.Parts[len(found.Parts)-1]
	covered := round(last.Start+last.Duration, 2)
	data["input"], data["chunks"], data["count"] = call.Args[0], parts, len(parts)
	data["chunk_seconds"], data["longest_chunk_seconds"], data["covered_seconds"] = o.Chunk, longest(found.Parts), covered
	data["clock"] = o.Clock
	if left := found.Analyzed - covered; left > 0.5 {
		say(call, "rest", fields{"Seconds": shown(covered)})
	}
	t.write(data, o)
	return contract.Outcome{Data: data}
}

func longest(parts []client.Chunk) float64 {
	var most float64
	for _, p := range parts {
		most = max(most, p.Duration)
	}
	return most
}
