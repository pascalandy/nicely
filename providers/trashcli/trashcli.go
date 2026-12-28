// Package trashcli moves local files and folders to the trash through Nicely.
package trashcli

import (
	"context"
	"embed"
	"errors"
	"os"

	"github.com/pascalandy/nicely/providers/trashcli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the trashcli commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{"trashcli put": handlePut},
}

type fields = map[string]any

var pathMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeProtectedPath:    "protected_path",
	client.CodeNoTrashFolder:    "no_trash_folder",
}

func mapError(call provider.Call, path string, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	shown := fields{"Path": provider.DisplayPath(path)}
	var refused *client.PathError
	if errors.As(err, &refused) {
		if name, ok := pathMessages[refused.Code]; ok {
			return provider.Fail(call, refused.Code, "trashcli.error."+name, "trashcli.hint."+name, fields{"Path": provider.DisplayPath(refused.Path)})
		}
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "trashcli.error.usage", "trashcli.hint."+usage.Hint, shown)
	}
	return provider.Fail(call, contract.Runtime, "trashcli.error.runtime", "trashcli.hint.runtime", shown)
}

func handlePut(ctx context.Context, call provider.Call) contract.Outcome {
	req := client.Request{IgnoreMissing: call.Flags["ignore-missing"] == "true", HomeFallback: call.Flags["home-fallback"] == "true"}
	if len(call.Args) > 0 {
		req.Path = call.Args[0]
	}
	c := client.Client{Manifest: manifest}
	target, err := c.Prepare(ctx, call, req)
	if err != nil {
		return mapError(call, req.Path, err)
	}
	force, dryRun := call.Flags["force"] == "true", call.Flags["dry-run"] == "true"
	shown := fields{"Path": provider.DisplayPath(req.Path)}
	data := fields{"path": req.Path, "missing": target == nil, "home_fallback": req.HomeFallback}
	if target != nil {
		data["kind"] = target.Kind()
	}
	if dryRun {
		data["dry_run"], data["confirmation_required"] = true, target != nil && !force
		pending := []provider.PendingCheck{}
		if target != nil {
			pending = append(pending, provider.PendingCheck{ID: "trash.move", Message: call.Printer.T("trashcli.pending.move")})
		}
		data["pending_checks"] = pending
	} else {
		data["trashed"] = target != nil
	}
	switch {
	case target == nil:
		provider.PrintLine(call, call.Printer.T("trashcli.text.missing", shown))
		return contract.Outcome{Data: data}
	case dryRun:
		provider.PrintLine(call, call.Printer.T("trashcli.text.planned", shown))
		return contract.Outcome{Data: data}
	case !force:
		if refusal := confirm(ctx, call, req.Path); refusal != nil {
			return *refusal
		}
	}
	trashed, err := c.Put(ctx, call, req, *target)
	if err != nil {
		return mapError(call, req.Path, err)
	}
	data["trash_folder"], data["trashed_path"], data["record_path"] = trashed.Folder, trashed.Path, trashed.Record
	shown["Trashed"] = provider.DisplayPath(trashed.Path)
	provider.PrintLine(call, call.Printer.T("trashcli.text.trashed", shown))
	return contract.Outcome{Data: data}
}

// confirm asks a human in a terminal. It returns the refusal, or nil after a yes.
func confirm(ctx context.Context, call provider.Call, path string) *contract.Outcome {
	key := "trashcli.confirm.required"
	shown := fields{"Path": provider.DisplayPath(path)}
	if call.Mode == contract.Interactive {
		yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: call.Printer.T("trashcli.confirm.question", shown),
			Choices:  call.Printer.T("confirm.choices"), Yes: call.Printer.T("confirm.yes"),
		})
		if err != nil {
			out := mapError(call, path, err)
			return &out
		}
		if yes {
			return nil
		}
		key = "trashcli.confirm.declined"
	}
	out := provider.Fail(call, contract.ConfirmationRequired, key, "trashcli.confirm.hint", shown)
	return &out
}
