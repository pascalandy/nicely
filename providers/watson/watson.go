// Package watson tracks the time spent on projects with Watson through Nicely.
package watson

import (
	"context"
	"embed"
	"errors"
	"os"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the watson commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"watson start": handleStart, "watson restart": handleRestart, "watson stop": handleStop, "watson cancel": handleCancel,
		"watson add": handleAdd, "watson rename": handleRename, "watson remove": handleRemove, "watson merge": handleMerge,
		"watson status": handleStatus, "watson log": handleLog, "watson report": handleReport, "watson aggregate": handleAggregate,
		"watson projects": listing("projects", names("project")), "watson tags": listing("tags", names("tag")), "watson frames": listing("ids", tool.IDs),
	},
}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

var subjectMessages = map[contract.Code]string{
	client.CodeFolderNotFound:   "folder_not_found",
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidData:      "invalid_data",
	client.CodeInvalidConfig:    "invalid_config",
	client.CodeInvalidInput:     "invalid_input",
	client.CodeTimerRunning:     "timer_running",
	client.CodeNoTimer:          "no_timer",
	client.CodeNoFrames:         "no_frames",
	client.CodeTimeConflict:     "time_conflict",
	client.CodeFrameNotFound:    "frame_not_found",
	client.CodeAmbiguousID:      "ambiguous_id",
	client.CodeUnknownName:      "unknown_name",
	client.CodeMergeConflict:    "merge_conflict",
	client.CodeDataChanged:      "data_changed",
	contract.Temporary:          "data_locked",
}

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var consent *client.ConsentError
	if errors.As(err, &consent) {
		return provider.Fail(call, contract.ConfirmationRequired, "watson.consent."+consent.Reason, "watson.consent.hint", about(consent))
	}
	var subject *client.SubjectError
	if errors.As(err, &subject) {
		if name, ok := subjectMessages[subject.Code]; ok {
			return provider.Fail(call, subject.Code, "watson.error."+name, "watson.hint."+name, fields{"Subject": provider.Display(subject.Subject)})
		}
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "watson.error.usage", "watson.hint."+usage.Field, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "watson.error.runtime", "watson.hint.runtime", nil)
}

func about(c *client.ConsentError) fields { return fields{"Subject": provider.Display(c.Subject)} }

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func argAt(call provider.Call, i int) string {
	if i < len(call.Args) {
		return call.Args[i]
	}
	return ""
}

// change runs a write, and runs it once more when the user types yes in a terminal.
func change(ctx context.Context, call provider.Call, work func(client.Write) (client.Changed, error)) (client.Changed, *contract.Outcome) {
	w := client.Write{Data: call.Flags["data"], Dry: on(call, "dry-run"), Force: on(call, "force")}
	result, err := work(w)
	var consent *client.ConsentError
	if errors.As(err, &consent) && call.Mode == contract.Interactive && !w.Dry {
		p := call.Printer
		yes, asked := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: p.T("watson.consent.ask"),
			Facts:    []tui.Fact{{Label: p.T("watson.consent.label"), Value: p.T("watson.consent."+consent.Reason, about(consent))}},
			Choices:  p.T("confirm.choices"),
			Yes:      p.T("confirm.yes"),
		})
		if asked == nil && yes {
			w.Force = true
			result, err = work(w)
		}
	}
	if err != nil {
		out := failure(call, err)
		return result, &out
	}
	return result, nil
}

// finish adds the keys that every write gives, and those of a plan.
func finish(call provider.Call, result client.Changed, data fields) contract.Outcome {
	data["folder"], data["created"], data["changed"], data["frame_count"] = result.Folder, result.Created, result.Wrote, result.Frames
	if on(call, "dry-run") {
		data["dry_run"] = true
		data["pending_checks"] = []provider.PendingCheck{}
		if result.Wrote {
			data["pending_checks"] = provider.PendingWrite(call.Printer, result.Replaces)
		}
		provider.PrintLine(call, call.Printer.T("watson.text.planned"))
	}
	return contract.Outcome{Data: data}
}
