// Package ddrescue rescues, maps, and fills images of damaged regular files through Nicely.
package ddrescue

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/ddrescue/client"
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

// Provider registers the ddrescue commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ddrescue copy":        handleRescue,
		"ddrescue resume":      handleRescue,
		"ddrescue simulate":    handleRescue,
		"ddrescue generate":    handleGenerate,
		"ddrescue fill":        handleFill,
		"ddrescue copy-within": handleWithin,
	},
}

type fields = map[string]any

// texts names the error and the hint of each code in the catalog.
var texts = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidMap:       "invalid_map",
	client.CodeFilesMismatch:    "files_mismatch",
	client.CodeNothingToDo:      "nothing_to_do",
	client.CodeNothingRescued:   "nothing_rescued",
	client.CodeOutputConflict:   "output_conflict",
	contract.UsageInvalid:       "usage",
	contract.Runtime:            "runtime",
}

func fail(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var refusal *client.Refusal
	if !errors.As(err, &refusal) {
		refusal = &client.Refusal{Code: contract.Runtime, Err: err}
	}
	data := fields{"Path": provider.Display(refusal.Path), "Detail": i18n.Clip(refusal.Error())}
	if refusal.Code == contract.ConfirmationRequired {
		return provider.Fail(call, refusal.Code, "confirm.required", "confirm.hint", data)
	}
	id := texts[refusal.Code]
	if refusal.Field == "content" {
		id = "files_differ"
	}
	hint := "ddrescue.hint." + id
	if refusal.Code == contract.UsageInvalid {
		hint += "_" + usageHint(refusal.Field)
	}
	return provider.Fail(call, refusal.Code, "ddrescue.error."+id, hint, data)
}

// usageHint names the hint for a wrong value.
func usageHint(field string) string {
	switch field {
	case "output", "position", "size", "output_position", "retries", "status":
		return field
	}
	return "input"
}

// confirm runs do, and asks once for each output that exists. With --force, it asks nothing.
func confirm(ctx context.Context, call provider.Call, outputs []string, do func(allowed []string) error) *contract.Outcome {
	var allowed []string
	if call.Flags["force"] == "true" {
		allowed = outputs
	}
	for {
		err := do(allowed)
		if err == nil {
			return nil
		}
		var refusal *client.Refusal
		if dryRun(call) || len(allowed) >= len(outputs) || !errors.As(err, &refusal) || refusal.Code != contract.ConfirmationRequired {
			out := fail(call, err)
			return &out
		}
		if yes, denied := provider.ConfirmOverwrite(ctx, call, refusal.Path); !yes {
			return &denied
		}
		allowed = append(allowed, refusal.Path)
	}
}

func dryRun(call provider.Call) bool { return call.Flags["dry-run"] == "true" }

func newClient(call provider.Call) client.Client {
	return client.Client{Manifest: manifest, Call: call, Input: arg(call, 0)}
}

func arg(call provider.Call, i int) string {
	if i < len(call.Args) {
		return call.Args[i]
	}
	return ""
}

func integer(call provider.Call, name string, unset int64) (int64, error) {
	raw, given := call.Flags[name]
	if !given {
		return unset, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || name == "size" && n == 0 {
		field := name
		if name == "output-position" {
			field = "output_position"
		}
		return 0, &client.Refusal{Code: contract.UsageInvalid, Field: field, Err: errors.New("invalid --" + name + " value")}
	}
	return n, nil
}

func area(call provider.Call) (client.Area, error) {
	var a client.Area
	var err error
	if a.Position, err = integer(call, "position", 0); err != nil {
		return a, err
	}
	if a.Size, err = integer(call, "size", 0); err != nil {
		return a, err
	}
	a.OutputPosition, err = integer(call, "output-position", -1)
	return a, err
}

// planned gives the answer of a dry run.
func planned(call provider.Call, text string, creates, replaces bool, data fields, extra ...provider.PendingCheck) contract.Outcome {
	provider.PrintLine(call, text)
	data["dry_run"], data["overwrite"] = true, replaces
	checks := provider.PendingWrite(call.Printer, replaces)
	if creates && replaces {
		checks = append(checks, provider.PendingWrite(call.Printer, false)...)
	}
	data["pending_checks"] = append(checks, extra...)
	return contract.Outcome{Data: data}
}

func handleRescue(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.RescueRequest{Input: arg(call, 0), Image: arg(call, 1), Map: arg(call, 2), DryRun: dryRun(call), Domain: call.Flags["domain"], FullSize: call.Flags["full-size"] == "true"}
	var err error
	if r.Area, err = area(call); err != nil {
		return fail(call, err)
	}
	data := fields{}
	switch call.Path {
	case "ddrescue resume":
		r.Resume = true
		if r.Retries, err = integer(call, "retries", 1); err != nil {
			return fail(call, err)
		}
		data["retries"] = r.Retries
	case "ddrescue simulate":
		r.TestMap, r.Image, r.Map = arg(call, 1), arg(call, 2), arg(call, 3)
		data["test_map"] = r.TestMap
	}
	_, hasDomain := call.Flags["domain"]
	if (hasDomain && r.Domain == "") || (call.Path == "ddrescue simulate" && r.TestMap == "") {
		return provider.Fail(call, contract.UsageInvalid, "ddrescue.error.empty_map_path", "ddrescue.hint.usage_input", nil)
	}
	var res client.RescueResult
	if out := confirm(ctx, call, []string{r.Image, r.Map}, func(allowed []string) error {
		r.Allowed = allowed
		res, err = newClient(call).Rescue(ctx, r)
		return err
	}); out != nil {
		return *out
	}
	data["input"], data["image"], data["map"], data["selected_bytes"] = r.Input, r.Image, r.Map, res.Selected
	text := fields{
		"Input": provider.Display(r.Input), "Image": provider.Display(r.Image), "Map": provider.Display(r.Map), "Selected": call.Printer.Size(res.Selected),
		"Rescued": call.Printer.Size(res.Rescued), "Bad": call.Printer.Size(res.Bad), "Pending": call.Printer.Size(res.Pending), "Areas": res.BadAreas,
	}
	if r.DryRun {
		check := provider.PendingCheck{
			ID:      "rescue.readability",
			Message: call.Printer.T("ddrescue.pending.readability"),
		}
		return planned(call, call.Printer.T("ddrescue.text.rescue_plan", text), res.Creates, res.Replaces, data, check)
	}
	addCounts(data, res.Counts)
	data["new_bytes"], data["image_bytes"] = res.New, res.ImageBytes
	id := "ddrescue.text.rescue_partial"
	if res.Complete() {
		id = "ddrescue.text.rescue_complete"
	}
	provider.PrintLine(call, call.Printer.T(id, text))
	return contract.Outcome{Data: data}
}

func addCounts(data fields, c client.Counts) {
	data["complete"], data["rescued_bytes"], data["bad_bytes"] = c.Complete(), c.Rescued, c.Bad
	data["pending_bytes"], data["bad_areas"] = c.Pending, c.BadAreas
}
