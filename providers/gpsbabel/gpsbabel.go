// Package gpsbabel converts, filters, and inspects files of GPS data through Nicely.
package gpsbabel

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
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

// Provider registers the gpsbabel commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"gpsbabel convert":       handleConvert,
		"gpsbabel merge":         handleConvert,
		"gpsbabel filter":        handleConvert,
		"gpsbabel show":          handleShow,
		"gpsbabel tag-photo":     handleTagPhoto,
		"gpsbabel last-position": handleLastPosition,
		"gpsbabel formats":       handleFormats,
		"gpsbabel filters":       handleFilters,
	},
}

type fields = map[string]any

// texts names the error and the hint of each code in the catalog.
var texts = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidInput:     "invalid_input",
	client.CodeInvalidVertices:  "invalid_vertices",
	client.CodeNoData:           "no_data",
	client.CodeFilterRefused:    "filter_refused",
	client.CodeEmptyResult:      "empty_result",
	client.CodeOutputRefused:    "output_refused",
	client.CodePointsLost:       "points_lost",
	client.CodeNoMatch:          "no_match",
	client.CodeOutputConflict:   "output_conflict",
	contract.UsageInvalid:       "usage",
	contract.Runtime:            "runtime",
}

// hinted lists the arguments and flags that have a hint of their own.
var hinted = []string{"output", "from", "to", "input-option", "output-option", "step", "name", "offset", "frame", "limit", "format"}

func fail(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var refusal *client.Refusal
	if !errors.As(err, &refusal) {
		refusal = &client.Refusal{Code: contract.Runtime, Err: err}
	}
	data := fields{"Path": provider.Display(refusal.Path), "Detail": strings.TrimSpace(i18n.Clip(refusal.Error())), "Lost": refusal.Lost}
	if refusal.Code == contract.ConfirmationRequired {
		return provider.Fail(call, refusal.Code, "confirm.required", "confirm.hint", data)
	}
	id := texts[refusal.Code]
	hint := "gpsbabel.hint." + id
	if refusal.Code == contract.UsageInvalid {
		field := "input"
		if slices.Contains(hinted, refusal.Field) {
			field = refusal.Field
		}
		hint += "." + field
	}
	return provider.Fail(call, refusal.Code, "gpsbabel.error."+id, hint, data)
}

// confirm runs do, and asks once for each output that exists. With --force, do gets every path that it asks for.
func confirm(ctx context.Context, call provider.Call, do func(allowed []string) error) *contract.Outcome {
	var allowed []string
	for {
		err := do(allowed)
		if err == nil {
			return nil
		}
		var refusal *client.Refusal
		if !errors.As(err, &refusal) || refusal.Code != contract.ConfirmationRequired || slices.Contains(allowed, refusal.Path) {
			out := fail(call, err)
			return &out
		}
		if call.Flags["force"] != "true" {
			if dryRun(call) {
				out := fail(call, err)
				return &out
			}
			if yes, denied := provider.ConfirmOverwrite(ctx, call, refusal.Path); !yes {
				return &denied
			}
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

func integer(call provider.Call, name string, unset, low, high int64) (int64, error) {
	raw, given := call.Flags[name]
	if !given {
		return unset, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < low || n > high {
		return 0, &client.Refusal{Code: contract.UsageInvalid, Field: name, Err: errors.New("invalid --" + name + " value")}
	}
	return n, nil
}

// finish adds the keys that each writing command shares, and gives its answer.
func finish(call provider.Call, id string, text, data fields, files int, replaced, bytes int64) contract.Outcome {
	if !dryRun(call) {
		data["bytes_written"] = bytes
		provider.PrintLine(call, call.Printer.T("gpsbabel.text."+id+"_done", text))
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("gpsbabel.text."+id+"_plan", text))
	data["dry_run"], data["overwrite"] = true, replaced > 0
	checks := []provider.PendingCheck{}
	if replaced > 0 {
		checks = append(checks, provider.PendingWrite(call.Printer, true)...)
	}
	if int64(files) > replaced {
		checks = append(checks, provider.PendingWrite(call.Printer, false)...)
	}
	data["pending_checks"] = checks
	return contract.Outcome{Data: data}
}
