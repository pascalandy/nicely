// Package clamav scans local files for malware through Nicely.
package clamav

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/clamav/client"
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

// Provider registers the clamav commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"clamav scan":      handleScan,
		"clamav scan-list": handleScanList,
		"clamav inspect":   handleInspect,
		"clamav copy":      handleCopy,
	},
}

type fields = map[string]any

var pathMessages = map[contract.Code]string{
	client.CodeDatabaseMissing:     "database_missing",
	client.CodeCertificatesMissing: "certificates_missing",
	client.CodeInvalidDatabase:     "invalid_database",
	client.CodeFileNotFound:        "file_not_found",
	client.CodePermissionDenied:    "permission_denied",
	client.CodeNoFiles:             "no_files",
	client.CodeScanLimit:           "scan_limit",
	client.CodeEncrypted:           "encrypted",
	client.CodeNotInfected:         "not_infected",
	client.CodeOutputConflict:      "output_conflict",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var path *client.PathError
	if errors.As(err, &path) {
		if name, ok := pathMessages[path.Code]; ok {
			return provider.Fail(call, path.Code, "clamav.error."+name, "clamav.hint."+name, fields{"Path": provider.Display(path.Path)})
		}
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "clamav.error.usage", "clamav.hint."+usage.Field, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "clamav.error.runtime", "clamav.hint.runtime", nil)
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func options(call provider.Call) client.Options {
	return client.Options{Database: call.Flags["database"], MaxBytes: call.Flags["max-bytes"]}
}

func handleScan(ctx context.Context, call provider.Call) contract.Outcome {
	report, err := client.Client{Manifest: manifest}.Scan(ctx, call, client.Request{
		Options: options(call), Paths: call.Args,
		Recursive: call.Flags["recursive"] == "true", AllMatches: call.Flags["all-matches"] == "true",
	})
	return answer(call, report, err)
}

func handleScanList(ctx context.Context, call provider.Call) contract.Outcome {
	report, err := client.Client{Manifest: manifest}.ScanList(ctx, call, argAt(call.Args, 0), client.Request{
		Options: options(call), Recursive: call.Flags["recursive"] == "true",
	})
	return answer(call, report, err)
}

// answer gives one result per file. A file that clamscan did not scan fails, so it never reads as clean.
func answer(call provider.Call, report client.Report, err error) contract.Outcome {
	if err != nil {
		return mapError(call, err)
	}
	onlyInfected := call.Flags["infected"] == "true"
	out := contract.Outcome{Warnings: warnings(call, report)}
	infected, failed, matches := 0, 0, 0
	for _, file := range report.Files {
		shown := fields{"Path": provider.Display(file.Path), "Matches": matchText(file.Matches)}
		item := contract.Item{Data: fields{"input": file.Path}}
		line := "clean"
		switch {
		case file.Err != nil:
			failed++
			line = "failed"
			item.Errors = mapError(call, file.Err).Errors
			shown["Reason"] = item.Errors[0].Message
		case len(file.Matches) > 0:
			infected++
			matches += len(file.Matches)
			line = "infected"
			item.Data = fields{"input": file.Path, "infected": true, "matches": file.Matches}
		default:
			if onlyInfected {
				continue
			}
			item.Data = fields{"input": file.Path, "infected": false, "matches": []string{}}
		}
		provider.PrintLine(call, call.Printer.T("clamav.text."+line, shown))
		out.Results = append(out.Results, item)
	}
	total := len(report.Files)
	data := fields{
		"files": total, "clean": total - infected - failed, "infected": infected, "failed": failed,
		"skipped": report.Skipped, "listed": len(out.Results), "match_count": matches, "database_signatures": report.Signatures,
	}
	out.Data = data
	provider.PrintLine(call, call.Printer.T("clamav.text.summary", fields{
		"Files": total, "Clean": data["clean"], "Infected": infected, "Failed": failed, "Skipped": report.Skipped,
	}))
	if failed > 0 {
		out.Errors = provider.Fail(call, contract.Runtime, "clamav.error.incomplete", "clamav.hint.incomplete",
			fields{"Failed": failed, "Files": total}).Errors
	}
	return out
}

func matchText(matches []string) string { return i18n.Clip(strings.Join(matches, ", ")) }

func warnings(call provider.Call, report client.Report) []contract.Problem {
	if !report.DatabaseOld {
		return nil
	}
	return provider.Fail(call, client.WarningDatabaseOld, "clamav.warning.database_old", "clamav.hint.database_old", nil).Errors
}

func handleInspect(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	result, err := client.Client{Manifest: manifest}.Inspect(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	matches := append([]string{}, result.Files[0].Matches...)
	line := "clamav.text.inspected"
	if len(matches) > 0 {
		line = "clamav.text.inspected_infected"
	}
	provider.PrintLine(call, call.Printer.T(line, fields{
		"Path": provider.Display(input), "Type": result.FileType, "Size": call.Printer.Size(result.Bytes),
		"Contents": result.Contents, "SHA256": result.SHA256, "Matches": matchText(matches),
	}))
	return contract.Outcome{Warnings: warnings(call, result.Report), Data: fields{
		"input": input, "infected": len(matches) > 0, "matches": matches, "bytes": result.Bytes, "file_type": result.FileType,
		"sha256": result.SHA256, "contained_files": result.Contents, "metadata": result.Metadata, "database_signatures": result.Signatures,
	}}
}

func handleCopy(ctx context.Context, call provider.Call) contract.Outcome {
	req := client.CopyRequest{
		Options: options(call), Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true",
	}
	c := client.Client{Manifest: manifest}
	result, err := c.Copy(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		result, err = c.Copy(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	matches := result.Files[0].Matches
	data := fields{"input": req.Input, "output": req.Output, "matches": matches, "database_signatures": result.Signatures}
	line := "clamav.text.copied"
	if req.DryRun {
		line = "clamav.text.copy_planned"
		data["dry_run"], data["overwrite"], data["input_bytes"] = true, result.Overwrite, result.Bytes
		data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
	} else {
		data["bytes_written"] = result.Bytes
	}
	provider.PrintLine(call, call.Printer.T(line, fields{
		"Input": provider.Display(req.Input), "Output": provider.Display(req.Output),
		"Size": call.Printer.Size(result.Bytes), "Matches": matchText(matches),
	}))
	return contract.Outcome{Data: data, Warnings: warnings(call, result.Report)}
}
