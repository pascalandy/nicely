// Package rsgain measures loudness and changes ReplayGain tags with rsgain through Nicely.
package rsgain

import (
	"context"
	"embed"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/rsgain/client"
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

// Provider registers the rsgain commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"rsgain scan":       handleScan,
		"rsgain tag":        handleTag,
		"rsgain untag":      handleUntag,
		"rsgain album scan": handleAlbumScan,
		"rsgain album tag":  handleAlbumTag,
	},
}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.OutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var file *client.FileError
	if errors.As(err, &file) {
		id := strings.ToLower(strings.TrimPrefix(string(file.Code), "RSGAIN_"))
		return provider.Fail(call, file.Code, "rsgain.error."+id, "rsgain.hint."+id, fields{"Path": provider.DisplayPath(file.Path)})
	}
	var overwrite *client.OverwriteError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.DisplayPath(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "rsgain.error.usage", "rsgain.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "rsgain.error.runtime", "rsgain.hint.runtime", nil)
}

func options(call provider.Call, album bool) (client.Options, error) {
	o := client.Options{Loudness: client.DefaultLoudness, PreventClipping: call.Flags["prevent-clipping"] == "true", Album: album}
	if raw, ok := call.Flags["loudness"]; ok {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return o, &client.UsageError{Hint: "loudness", Detail: "the target loudness is not a whole number"}
		}
		o.Loudness = n
	}
	return o, nil
}

func say(call provider.Call, id string, data fields) {
	provider.PrintLine(call, call.Printer.T("rsgain.text."+id, data))
}

func number(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }

// measured returns the keys of one measured file, and prints its line.
func measured(call provider.Call, input string, l client.Level) fields {
	data := fields{
		"input": input, "loudness_lufs": nil, "gain_db": l.Gain, "peak": l.Peak,
		"measurable": l.Measurable, "clipping_adjusted": l.Clipping,
	}
	shown := fields{"Input": provider.DisplayPath(input)}
	if !l.Measurable {
		say(call, "silent", shown)
		return data
	}
	data["loudness_lufs"] = l.Loudness
	shown["Loudness"], shown["Gain"], shown["Peak"] = number(l.Loudness, 2), number(l.Gain, 2), number(l.Peak, 6)
	say(call, "track", shown)
	if l.Clipping {
		say(call, "adjusted", nil)
	}
	return data
}

// albumKeys returns the keys of an album, and prints its line.
func albumKeys(call provider.Call, count int, o client.Options, l client.Level) fields {
	say(call, "album", fields{"Loudness": number(l.Loudness, 2), "Gain": number(l.Gain, 2), "Peak": number(l.Peak, 6)})
	if l.Clipping {
		say(call, "adjusted", nil)
	}
	return fields{
		"count": count, "target_lufs": o.Loudness, "album_loudness_lufs": l.Loudness, "album_gain_db": l.Gain,
		"album_peak": l.Peak, "album_clipping_adjusted": l.Clipping,
	}
}

func scan(ctx context.Context, call provider.Call, album bool) (client.Scan, client.Options, []contract.Item, *contract.Outcome) {
	o, err := options(call, album)
	var result client.Scan
	if err == nil {
		result, err = tool.Scan(ctx, call, call.Args, o)
	}
	if err != nil {
		out := mapError(call, err)
		return result, o, nil, &out
	}
	items := make([]contract.Item, len(result.Tracks))
	for i, l := range result.Tracks {
		items[i].Data = measured(call, call.Args[i], l)
	}
	return result, o, items, nil
}

func handleScan(ctx context.Context, call provider.Call) contract.Outcome {
	result, o, items, failed := scan(ctx, call, false)
	if failed != nil {
		return *failed
	}
	loudest, gain, peak, adjusted := math.Inf(-1), math.Inf(-1), 0.0, 0
	for _, l := range result.Tracks {
		peak, gain = max(peak, l.Peak), max(gain, l.Gain)
		if l.Clipping {
			adjusted++
		}
		if l.Measurable {
			loudest = max(loudest, l.Loudness)
		}
	}
	data := fields{
		"count": len(items), "target_lufs": o.Loudness, "loudest_lufs": nil,
		"highest_gain_db": gain, "highest_peak": peak, "adjusted_count": adjusted,
	}
	if !math.IsInf(loudest, -1) {
		data["loudest_lufs"] = loudest
	}
	return contract.Outcome{Data: data, Results: items}
}

func handleAlbumScan(ctx context.Context, call provider.Call) contract.Outcome {
	result, o, items, failed := scan(ctx, call, true)
	if failed != nil {
		return *failed
	}
	return contract.Outcome{Data: albumKeys(call, len(items), o, result.Album), Results: items}
}
