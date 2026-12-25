// Package testdisk lists the partitions of raw disk image files through Nicely.
package testdisk

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/testdisk/client"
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

// Provider registers the testdisk commands and their catalog.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"testdisk list": handleList,
		"testdisk log":  handleLog,
	},
}

type fields = map[string]any

// pathMessages names the messages of each code that refuses a path.
var pathMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidImage:     "invalid_image",
	client.CodeOutputConflict:   "output_conflict",
}

func fail(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var path *client.PathError
	var format *client.FormatError
	var overwrite *client.OverwriteRequiredError
	var usage *client.UsageError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &path):
		id := pathMessages[path.Code]
		return provider.Fail(call, path.Code, "testdisk.error."+id, "testdisk.hint."+id, fields{"Path": provider.Display(path.Path)})
	case errors.As(err, &format):
		id := "unsupported_image"
		if format.Compressed {
			id = "compressed_image"
		}
		return provider.Fail(call, client.CodeUnsupportedImage, "testdisk.error."+id, "testdisk.hint."+id,
			fields{"Path": provider.Display(format.Path), "Format": format.Format})
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "testdisk.error.usage", "testdisk.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "testdisk.error.runtime", "testdisk.hint.runtime", nil)
}

func listing(l client.Listing) fields {
	partitions := make([]fields, 0, len(l.Partitions))
	for _, p := range l.Partitions {
		var number any
		if p.Number > 0 {
			number = p.Number
		}
		partitions = append(partitions, fields{
			"number": number, "status": p.Status, "type": p.Type,
			"first_sector": p.First, "last_sector": p.Last, "sectors": p.Sectors,
			"names": p.Names, "detail": p.Detail,
		})
	}
	return fields{
		"image": l.Image, "size_bytes": l.Bytes, "sector_size": l.SectorSize,
		"partition_count": l.Count(), "fits_image": l.Fits, "partitions": partitions,
	}
}

func printListing(call provider.Call, l client.Listing) {
	provider.PrintLine(call, call.Printer.T("testdisk.text.list", fields{
		"Image": provider.Display(l.Image), "Size": call.Printer.Size(l.Bytes), "Count": l.Count(), "Sector": l.SectorSize,
	}))
	for _, p := range l.Partitions {
		shown := make([]string, 0, len(p.Names))
		for _, name := range p.Names {
			shown = append(shown, provider.Display(name))
		}
		number := any("-")
		if p.Number > 0 {
			number = p.Number
		}
		provider.PrintLine(call, strings.TrimRight(call.Printer.T("testdisk.text.partition", fields{
			"Number": number, "Status": p.Status, "Type": p.Type, "First": p.First, "Last": p.Last,
			"Sectors": p.Sectors, "Names": strings.Join(shown, " "),
		}), " "))
	}
	if !l.Fits {
		provider.PrintLine(call, call.Printer.T("testdisk.text.cut", nil))
	}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	l, err := client.Client{Manifest: manifest}.List(ctx, call, call.Args[0])
	if err != nil {
		return fail(call, err)
	}
	printListing(call, l)
	return contract.Outcome{Data: listing(l)}
}

func handleLog(ctx context.Context, call provider.Call) contract.Outcome {
	c := client.Client{Manifest: manifest}
	r := client.LogRequest{
		Image: call.Args[0], Output: call.Args[1],
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	res, err := c.Log(ctx, call, r)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !r.DryRun && !r.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = c.Log(ctx, call, r)
	}
	if err != nil {
		return fail(call, err)
	}
	paths := fields{"Image": provider.Display(res.Image), "Output": provider.Display(res.Output)}
	if r.DryRun {
		provider.PrintLine(call, call.Printer.T("testdisk.text.log_dry_run", paths))
		return contract.Outcome{Data: fields{
			"dry_run": true, "image": res.Image, "output": res.Output, "size_bytes": res.Bytes, "overwrite": res.Overwrite,
			"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	printListing(call, res.Listing)
	paths["Type"] = res.TableType
	id := "testdisk.text.log_default"
	if res.TableDetected {
		id = "testdisk.text.log_detected"
	}
	provider.PrintLine(call, call.Printer.T(id, paths))
	data := listing(res.Listing)
	data["output"], data["bytes_written"] = res.Output, res.Written
	data["table_type"], data["table_detected"] = res.TableType, res.TableDetected
	return contract.Outcome{Data: data}
}
