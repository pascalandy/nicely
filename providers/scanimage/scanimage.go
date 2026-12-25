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
	"github.com/pascalandy/nicely/sdk/i18n"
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
		data := fields{"Count": incomplete.Done, "Last": provider.Display(incomplete.Last), "Cause": ""}
		if len(cause) > 0 {
			data["Cause"] = cause[0].Message
		}
		return provider.Fail(call, client.CodeBatchIncomplete, "scanimage.error.incomplete", "scanimage.hint.incomplete", data)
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
		return provider.Display(text)
	}
	return i18n.Clip(text)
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
		line(call, "count", fields{"Count": len(list)})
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

type work func(context.Context, provider.Call, client.Request) (client.Result, error)

// write runs a scan, and asks for each occupied output in a terminal.
func write(ctx context.Context, call provider.Call, r client.Request, run work) (client.Result, *contract.Outcome) {
	r.DryRun, r.Force, r.Format = call.Flags["dry-run"] == "true", call.Flags["force"] == "true", call.Flags["format"]
	if len(call.Args) > 0 {
		r.Output = call.Args[0]
	}
	res, err := run(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	var incomplete *client.IncompleteError
	if errors.As(err, &occupied) && !errors.As(err, &incomplete) && !r.DryRun {
		for _, path := range occupied.Paths {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return res, &denied
			}
		}
		r.Confirmed = occupied.Paths
		res, err = run(ctx, call, r)
	}
	if err != nil {
		out := failure(call, err)
		return res, &out
	}
	return res, nil
}

func plan(call provider.Call, res client.Result) fields {
	checks := append(provider.PendingWrite(call.Printer, res.Replaces),
		provider.PendingCheck{ID: "scanner.scan", Message: call.Printer.T("scanimage.pending.scan")})
	return fields{"dry_run": true, "overwrite": res.Replaces, "pending_checks": checks, "format": res.Format}
}

func saved(call provider.Call, p client.Page) fields {
	line(call, "saved", fields{"Output": provider.Display(p.Path), "Width": p.Width, "Height": p.Height, "Size": call.Printer.Size(p.Bytes)})
	return fields{"width": p.Width, "height": p.Height, "bits_per_pixel": p.Bits, "bytes_written": p.Bytes}
}

func scan(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 600)
	if err != nil {
		return failure(call, err)
	}
	res, problem := write(ctx, call, client.Request{Target: t}, api().Scan)
	if problem != nil {
		return *problem
	}
	var data fields
	page := res.Pages[0]
	if call.Flags["dry-run"] == "true" {
		data = plan(call, res)
		line(call, "plan", fields{"Output": provider.Display(page.Path)})
	} else {
		data = saved(call, page)
		data["format"] = res.Format
	}
	data["output"] = page.Path
	return contract.Outcome{Data: changes(call, data, res.Adjusted)}
}

func batch(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 3600)
	r := client.Request{Target: t}
	for _, n := range []struct {
		name                string
		into                *int
		fallback, low, high int
	}{{"count", &r.Count, 0, 1, client.MaxPages}, {"start", &r.Start, 1, 0, 1_000_000}, {"increment", &r.Increment, 1, 1, 1000}} {
		if err == nil {
			*n.into, err = number(call, n.name, n.fallback, n.low, n.high)
		}
	}
	if err == nil && (r.Count == 0) != (call.Flags["until-empty"] == "true") {
		err = &client.Error{Code: contract.UsageInvalid, Reason: "number", Value: "--count"}
	}
	if err != nil {
		return failure(call, err)
	}
	res, problem := write(ctx, call, r, api().Batch)
	if problem != nil {
		return *problem
	}
	data, dry, outputs := fields{"format": res.Format, "feeder_empty": res.FeederEmpty}, call.Flags["dry-run"] == "true", []fields{}
	if dry {
		data = plan(call, res)
	}
	for _, p := range res.Pages {
		entry := fields{}
		if dry {
			line(call, "plan", fields{"Output": provider.Display(p.Path)})
		} else {
			entry = saved(call, p)
		}
		entry["path"], entry["page"] = p.Path, p.Number
		outputs = append(outputs, entry)
	}
	data["outputs"] = outputs
	if len(outputs) > 0 {
		data["pages"] = len(outputs)
	} else {
		line(call, "plan_empty", fields{"Output": provider.Display(call.Args[0])})
	}
	if res.FeederEmpty {
		line(call, "empty", nil)
	}
	return contract.Outcome{Data: changes(call, data, res.Adjusted)}
}
