package exiftool

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/providers/exiftool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type writer func(context.Context, client.Client, provider.Call, client.Target) (client.Written, error)

// writes gives each command that publishes a file the same consent, plan, and answer.
func writes(run writer) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		t := client.Target{Force: on(call, "force"), DryRun: on(call, "dry-run")}
		result, err := run(ctx, newClient(), call, t)
		var typed *client.Error
		if errors.As(err, &typed) && typed.Code == contract.ConfirmationRequired {
			if t.DryRun {
				return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(typed.Value)})
			}
			yes, denied := provider.ConfirmOverwrite(ctx, call, typed.Value)
			if !yes {
				return denied
			}
			t.Force = true
			result, err = run(ctx, newClient(), call, t)
		}
		if err != nil {
			return mapError(call, err)
		}
		if t.DryRun {
			provider.PrintLine(call, call.Printer.T("exiftool.text.planned", fields{"Path": provider.Display(result.Output)}))
			return contract.Outcome{Data: fields{"dry_run": true, "output": result.Output, "overwrite": result.Overwrite, "pending_checks": provider.PendingWrite(call.Printer, result.Overwrite)}}
		}
		provider.PrintLine(call, call.Printer.T("exiftool.text.saved", fields{"Path": provider.Display(result.Output), "Size": call.Printer.Size(result.Bytes)}))
		return contract.Outcome{Data: fields{
			"output": result.Output, "bytes_written": result.Bytes, "warning_count": result.Warnings, "content_verified": result.Verified,
		}}
	}
}

func to(t client.Target, output string) client.Target {
	t.Output = output
	return t
}

// exportFormats and importFormats give the format of a report and of a table by extension.
var (
	exportFormats = map[string]string{
		"csv": "csv", "json": "json", "xml": "xml", "html": "html", "php": "php", "args": "args",
		"tab": "tab", "tsv": "tab", "text": "text", "txt": "text",
	}
	importFormats = map[string]string{"csv": "csv", "json": "json"}
)

func formatOf(path string, known map[string]string, fallback string) string {
	if name, ok := known[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]; ok {
		return name
	}
	return fallback
}

func export(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Export(ctx, call, option(call, "format", formatOf(call.Flags["output"], exportFormats, "csv")), query(call, call.Args), to(t, call.Flags["output"]))
}

func plot(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Plot(ctx, call, query(call, call.Args), to(t, call.Flags["output"]))
}

func dump(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Dump(ctx, call, arg(call, 0), option(call, "format", "html"), to(t, arg(call, 1)))
}

func extract(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Extract(ctx, call, arg(call, 0), arg(call, 1), to(t, arg(call, 2)))
}

func set(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	change := client.Change{Assign: call.Lists["assign"], Add: call.Lists["add"], Remove: call.Lists["remove"], FromFile: call.Lists["from-file"]}
	return c.Set(ctx, call, arg(call, 0), change, to(t, arg(call, 1)))
}

func strip(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Strip(ctx, call, arg(call, 0), call.Lists["group"], call.Lists["keep"], on(call, "everything"), to(t, arg(call, 1)))
}

func copyTags(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Copy(ctx, call, arg(call, 0), arg(call, 1), call.Lists["tag"], to(t, arg(call, 2)))
}

func shift(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Shift(ctx, call, arg(call, 0), call.Flags["by"], call.Lists["tag"], to(t, arg(call, 1)))
}

func geotag(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Geotag(ctx, call, arg(call, 0), arg(call, 1), call.Flags["utc-offset"], call.Flags["sync"], to(t, arg(call, 2)))
}

func importTags(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Import(ctx, call, arg(call, 0), arg(call, 1), option(call, "format", formatOf(arg(call, 1), importFormats, "json")), to(t, arg(call, 2)))
}

func sidecar(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Sidecar(ctx, call, arg(call, 0), to(t, arg(call, 1)))
}

func create(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Create(ctx, call, call.Lists["assign"], to(t, arg(call, 0)))
}

func rename(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Rename(ctx, call, arg(call, 0), arg(call, 1), option(call, "tag", "DateTimeOriginal"), option(call, "name-format", "%Y%m%d_%H%M%S"), t)
}

func database(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Database(ctx, call, option(call, "kind", "tags"), to(t, arg(call, 0)))
}

func restore(ctx context.Context, c client.Client, call provider.Call, t client.Target) (client.Written, error) {
	return c.Restore(ctx, call, arg(call, 0), to(t, arg(call, 1)))
}
