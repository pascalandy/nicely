// Package scanimage scans pages from a local scanner through Nicely.
package scanimage

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pascalandy/nicely/providers/scanimage/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the scanimage commands and their catalogs.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"scanimage devices": devices, "scanimage options": options, "scanimage check": check,
	"scanimage scan": scan, "scanimage batch": batch,
}}

type fields = map[string]any

func api() client.Client { return client.Client{Manifest: manifest} }

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var incomplete *client.IncompleteError
	var overwrite *client.OverwriteRequiredError
	var typed *client.Error
	switch {
	case errors.As(err, &incomplete):
		cause := failure(call, incomplete.Cause).Errors
		data := fields{"Last": strconv.Quote(incomplete.Last), "Cause": ""}
		if len(cause) > 0 {
			data["Cause"] = cause[0].Message
		}
		hint := "scanimage.hint.incomplete"
		if incomplete.Gap {
			hint = "scanimage.hint.gap"
		}
		return contract.Outcome{Errors: []contract.Problem{{
			Code:    client.CodeBatchIncomplete,
			Message: call.Printer.N("scanimage.error.incomplete", incomplete.Done, data),
			Hint:    call.Printer.T(hint, data),
		}}}
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Paths[0])})
	case !errors.As(err, &typed):
		typed = &client.Error{Code: contract.Runtime, Reason: "runtime", Value: err.Error()}
	}
	return provider.Fail(call, typed.Code, "scanimage.error."+typed.Reason, "scanimage.hint."+typed.Reason, fields{"Value": provider.Display(typed.Value)})
}

// number reads an integer flag, and refuses a value outside its range.
func number(call provider.Call, name string, fallback, low, high int) (int, error) {
	value, given := call.Flags[name]
	if !given {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, &client.Error{Code: contract.UsageInvalid, Reason: "number", Value: "--" + name + "=" + value}
	}
	return n, nil
}

func timeout(call provider.Call, fallback int) (time.Duration, error) {
	seconds, err := number(call, "timeout", fallback, 1, 86400)
	return time.Duration(seconds) * time.Second, err
}

func target(call provider.Call, seconds int) (client.Target, error) {
	limit, err := timeout(call, seconds)
	if err != nil {
		return client.Target{}, err
	}
	settings, err := client.ParseSettings(call.Lists["set"])
	return client.Target{Device: call.Flags["device"], Settings: settings, Timeout: limit}, err
}

// plain keeps a printable text whole, and quotes one that could change the terminal.
func plain(text string) string {
	if strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(text)
	}
	return text
}

// line prints a text whose data can come from the scanner.
func line(call provider.Call, id string, data fields) {
	for key, value := range data {
		if text, ok := value.(string); ok {
			data[key] = plain(text)
		}
	}
	provider.PrintLine(call, call.Printer.T("scanimage.text."+id, data))
}

func devices(ctx context.Context, call provider.Call) contract.Outcome {
	limit, err := timeout(call, 120)
	if err != nil {
		return failure(call, err)
	}
	found, skipped, err := api().Devices(ctx, call, call.Lists["backend"], limit)
	if err != nil {
		return failure(call, err)
	}
	list := []fields{}
	for _, d := range found {
		list = append(list, fields{"name": d.Name, "vendor": d.Vendor, "model": d.Model, "type": d.Type})
		provider.PrintLine(call, plain(strings.Join([]string{d.Name, d.Vendor, d.Model, d.Type}, "  ")))
	}
	if len(list) == 0 {
		line(call, "none", nil)
	} else {
		provider.PrintLine(call, call.Printer.N("scanimage.text.count", len(list)))
	}
	if len(skipped) > 0 {
		line(call, "skipped", fields{"Names": strings.Join(skipped, ", ")})
	}
	return contract.Outcome{Data: fields{"devices": list, "count": len(list), "skipped_backends": skipped}}
}

// changes prints and returns the values that the scanner changed.
func changes(call provider.Call, data fields, adjusted []client.Adjustment) fields {
	list := []fields{}
	for _, a := range adjusted {
		list = append(list, fields{"option": a.Option, "requested": a.Requested, "used": a.Used})
		line(call, "adjusted", fields{"Option": a.Option, "Requested": a.Requested, "Used": a.Used})
	}
	data["device"], data["adjusted"], data["adjusted_count"] = call.Flags["device"], list, len(list)
	return data
}

func options(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 120)
	if err != nil {
		return failure(call, err)
	}
	found, adjusted, err := api().Options(ctx, call, t)
	if err != nil {
		return failure(call, err)
	}
	list, active := []fields{}, 0
	for _, o := range found {
		entry := fields{
			"name": o.Name, "group": o.Group, "description": o.Description, "syntax": o.Syntax,
			"choices": append([]string{}, o.Choices...), "state": o.State,
		}
		text := "no_value"
		if o.HasValue {
			entry["value"], text = o.Value, "option"
		}
		if o.State != "inactive" {
			active++
		}
		line(call, text, fields{"Name": o.Name, "Syntax": o.Syntax, "Value": o.Value, "State": o.State})
		list = append(list, entry)
	}
	return contract.Outcome{Data: changes(call, fields{"options": list, "count": len(list), "active_count": active}, adjusted)}
}

func check(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 120)
	if err != nil {
		return failure(call, err)
	}
	adjusted, err := api().Check(ctx, call, t)
	if err != nil {
		return failure(call, err)
	}
	line(call, "valid", nil)
	return contract.Outcome{Data: changes(call, fields{"valid": true, "settings_count": len(t.Settings)}, adjusted)}
}
