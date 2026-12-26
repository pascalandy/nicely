// Package fastfetch reports the facts of this computer with fastfetch through Nicely.
package fastfetch

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the fastfetch commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"fastfetch show":          handleShow,
		"fastfetch render":        handleRender,
		"fastfetch watch":         handleWatch,
		"fastfetch run":           handleRun,
		"fastfetch config create": handleCreate,
		"fastfetch modules list":  handleModules,
		"fastfetch logos list":    handleLogos,
		"fastfetch logos show":    handleArts,
		"fastfetch presets list":  list("presets", client.Client.Presets),
		"fastfetch features list": list("features", client.Client.Features),
		"fastfetch paths config":  list("paths", client.Client.ConfigPaths),
		"fastfetch paths data":    list("paths", client.Client.DataPaths),
		"fastfetch structure":     list("modules", client.Client.Structure),
	},
}

type fields = map[string]any

func newClient(call provider.Call) client.Client {
	return client.Client{Manifest: manifest, Call: call}
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if !errors.As(err, &typed) {
		typed = &client.Error{Code: contract.Runtime, Reason: "runtime"}
	}
	value := provider.Display(typed.Value)
	if typed.Code == contract.ConfirmationRequired {
		return provider.Fail(call, typed.Code, "confirm.required", "confirm.hint", fields{"Path": value})
	}
	return provider.Fail(call, typed.Code, "fastfetch.error."+typed.Reason, "fastfetch.hint."+typed.Reason, fields{"Value": value})
}

func needsConfirmation(err error) bool {
	var typed *client.Error
	return errors.As(err, &typed) && typed.Code == contract.ConfirmationRequired
}

// source reads where the modules of a report come from.
func source(call provider.Call) (client.Source, error) {
	for _, name := range []string{"config", "preset"} {
		if value, given := call.Flags[name]; given && value == "" {
			return client.Source{}, client.Usage("empty_value", "--"+name)
		}
	}
	return client.Source{Modules: call.Args, Config: call.Flags["config"], Preset: call.Flags["preset"]}, nil
}

// number reads a whole number between low and high, or returns otherwise.
func number(call provider.Call, name string, low, high, otherwise int) (int, error) {
	value, given := call.Flags[name]
	if !given {
		return otherwise, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, client.Usage("range_"+name, value)
	}
	return n, nil
}

func style(call provider.Call) (client.Style, error) {
	out := client.Style{
		Logo:  client.Logo{Type: call.Flags["logo-type"], Source: call.Flags["logo"]},
		Color: call.Flags["color"] == "true", ShowErrors: call.Flags["show-errors"] == "true",
	}
	if value, given := call.Flags["logo"]; given && value == "" {
		return out, client.Usage("empty_value", "--logo")
	}
	var err error
	if out.Logo.Width, err = number(call, "logo-width", 1, client.MaxCells, 0); err != nil {
		return out, err
	}
	out.Logo.Height, err = number(call, "logo-height", 1, client.MaxCells, 0)
	return out, err
}

func handleShow(ctx context.Context, call provider.Call) contract.Outcome {
	from, err := source(call)
	if err != nil {
		return mapError(call, err)
	}
	facts, err := newClient(call).Show(ctx, from, call.Flags["timings"] == "true")
	if err != nil {
		return mapError(call, err)
	}
	return contract.Outcome{Data: report(call, facts)}
}

func handleRender(ctx context.Context, call provider.Call) contract.Outcome {
	from, err := source(call)
	if err != nil {
		return mapError(call, err)
	}
	look, err := style(call)
	if err != nil {
		return mapError(call, err)
	}
	text, missing, err := newClient(call).Render(ctx, from, look)
	if err != nil {
		return mapError(call, err)
	}
	data := drawn(call, text)
	data["image"] = look.Logo.IsImage()
	data["missing"], data["undetected"] = absent(call, missing, look.ShowErrors), len(missing)
	return contract.Outcome{Data: data}
}

func handleWatch(ctx context.Context, call provider.Call) contract.Outcome {
	from, err := source(call)
	if err != nil {
		return mapError(call, err)
	}
	look, err := style(call)
	if err != nil {
		return mapError(call, err)
	}
	interval, err := number(call, "interval", client.MinInterval, client.MaxInterval, 1000)
	if err != nil {
		return mapError(call, err)
	}
	count, err := number(call, "frames", 1, client.MaxFrames, 5)
	if err != nil {
		return mapError(call, err)
	}
	if int64(interval)*int64(count) > client.MaxWatch.Milliseconds() {
		return mapError(call, client.Usage("too_long", strconv.Itoa(interval*count/1000)))
	}
	frames, missing, err := newClient(call).Watch(ctx, from, look, interval, count)
	if err != nil {
		return mapError(call, err)
	}
	for _, frame := range frames {
		provider.PrintLine(call, frame)
	}
	return contract.Outcome{Data: fields{
		"frames": frames, "count": len(frames), "changed": changed(frames), "interval_ms": interval,
		"missing": absent(call, missing, false), "undetected": len(missing),
	}}
}

// changed reports whether two frames differ.
func changed(frames []string) bool {
	for _, frame := range frames[1:] {
		if frame != frames[0] {
			return true
		}
	}
	return false
}
