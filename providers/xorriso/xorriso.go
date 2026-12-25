// Package xorriso provides bounded commands for local ISO 9660 image files. It never uses a disc drive.
package xorriso

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the xorriso commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"xorriso info":             info,
		"xorriso list":             listing,
		"xorriso usage":            usage,
		"xorriso boot-records":     bootRecords,
		"xorriso system-area":      systemArea,
		"xorriso check":            check,
		"xorriso verify-files":     verifyFiles,
		"xorriso compare":          compare,
		"xorriso attributes":       attributes,
		"xorriso mount-command":    mountCommand,
		"xorriso create":           writes(0, create),
		"xorriso mkisofs":          writes(0, mkisofs),
		"xorriso add":              writes(1, add),
		"xorriso add-bytes":        writes(1, addBytes),
		"xorriso update":           writes(1, update),
		"xorriso remove":           writes(1, remove),
		"xorriso move":             writes(1, move),
		"xorriso mkdir":            writes(1, makeFolder),
		"xorriso link":             writes(1, symlink),
		"xorriso clone":            writes(1, clone),
		"xorriso set":              writes(1, set),
		"xorriso hide":             writes(1, hide),
		"xorriso filter":           writes(1, filter),
		"xorriso label":            writes(1, label),
		"xorriso set-boot":         writes(1, setBoot),
		"xorriso remove-boot":      writes(1, removeBoot),
		"xorriso append-partition": writes(1, appendPartition),
		"xorriso append-session":   writes(1, appendSession),
		"xorriso revert-session":   writes(1, revertSession),
		"xorriso blank":            writes(1, blank),
		"xorriso extract":          extract,
		"xorriso extract-boot":     extractBoot,
		"xorriso extract-file":     writes(2, extractFile),
		"xorriso extract-bytes":    writes(4, extractBytes),
		"xorriso join":             writes(1, joinFiles),
		"xorriso paste":            writes(3, paste),
	},
}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

// optional returns an argument that the caller can leave out.
func optional(call provider.Call, index int, other string) string {
	if index < len(call.Args) {
		return call.Args[index]
	}
	return other
}

// integer reads a number that a person wrote. Any other text is a refusal that names it.
func integer(text string) (int64, error) {
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, &client.SubjectError{Reason: client.BadValue, Subject: text}
	}
	return value, nil
}

func fail(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var refused *client.SubjectError
	if errors.As(err, &refused) {
		data := fields{"Subject": provider.Display(refused.Subject), "Path": provider.Display(refused.Subject)}
		if refused.Reason == client.OverwriteRequired {
			return provider.Fail(call, refused.Code(), "confirm.required", "confirm.hint", data)
		}
		return provider.Fail(call, refused.Code(), "xorriso.error."+string(refused.Reason), "xorriso.hint."+string(refused.Reason), data)
	}
	return provider.Fail(call, contract.Runtime, "xorriso.error.runtime", "xorriso.hint.runtime", nil)
}

type writer func(context.Context, provider.Call, client.Target) (client.Written, error)

// writes runs a command that writes one file. index is the argument that names the file.
func writes(index int, write writer) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		target := client.Target{Output: call.Args[index], Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true"}
		result, err := write(ctx, call, target)
		var refused *client.SubjectError
		if errors.As(err, &refused) && refused.Reason == client.OverwriteRequired && !target.DryRun {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, refused.Subject)
			if !confirmed {
				return denied
			}
			target.Force = true
			result, err = write(ctx, call, target)
		}
		if err != nil {
			return fail(call, err)
		}
		output := provider.Display(result.Output)
		if target.DryRun {
			provider.PrintLine(call, call.Printer.T("xorriso.text.planned", fields{"Output": output, "Size": call.Printer.Size(result.Estimate)}))
			return contract.Outcome{Data: fields{
				"dry_run": true, "output": result.Output, "overwrite": result.Overwrite, "estimated_bytes": result.Estimate,
				"pending_checks": provider.PendingWrite(call.Printer, result.Overwrite),
			}}
		}
		data := fields{"output": result.Output, "bytes_written": result.BytesWritten}
		if result.Image == nil {
			provider.PrintLine(call, call.Printer.T("xorriso.text.saved", fields{"Output": output, "Size": call.Printer.Size(result.BytesWritten)}))
			return contract.Outcome{Data: data}
		}
		provider.PrintLine(call, call.Printer.T("xorriso.text.written", fields{
			"Output": output, "Size": call.Printer.Size(result.BytesWritten), "Entries": result.Entries,
			"Added": result.Added, "Removed": result.Removed, "Changed": result.Changed,
		}))
		bios, efi := result.Image.Platforms()
		data["entries"], data["entries_added"] = result.Entries, result.Added
		data["entries_removed"], data["entries_changed"] = result.Removed, result.Changed
		data["settings_verified"], data["joliet"] = result.Verified, result.Image.Joliet
		data["bios_boot_images"], data["efi_boot_images"] = bios, efi
		data["partitions"], data["sessions"] = result.Image.Partitions(), len(result.Image.Sessions)
		return contract.Outcome{Data: data}
	}
}
