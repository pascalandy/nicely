package mupdftools

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type writer func(context.Context, client.Client, *input, client.Target) (client.Written, error)

// writing turns one writing job into a handler with the shared confirmation, dry run, and answer.
func writing(run writer) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		dry := call.Flags["dry-run"] == "true"
		to := client.Target{Force: call.Flags["force"] == "true", DryRun: dry}
		in := &input{Call: call}
		result, err := run(ctx, newClient(), in, to)
		var occupied *client.OverwriteRequiredError
		if errors.As(err, &occupied) && !dry && !to.Force {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
			if !confirmed {
				return denied
			}
			to.Force = true
			result, err = run(ctx, newClient(), &input{Call: call}, to)
		}
		if err != nil {
			return failed(call, err)
		}
		data := fields{"inputs": result.Inputs, "output": result.Output}
		if result.Format != "" {
			data["format"] = result.Format
		}
		if result.Kind != "" {
			data["kind"] = result.Kind
		}
		if result.Pages > 0 {
			data["pages"] = result.Pages
		}
		if call.Path == "mupdftools encrypt" {
			data["key_bits"], data["aes"] = result.KeyBits, result.AES
		}
		if call.Path == "mupdftools clean" {
			data["repaired"] = result.Repaired
			if result.Repaired {
				provider.PrintLine(call, call.Printer.T("mupdftools.text.repaired", fields{"Input": provider.Display(result.Inputs[0])}))
			}
		}
		shown := fields{"Input": provider.Display(result.Inputs[0]), "Output": provider.Display(result.Output)}
		if dry {
			data["dry_run"], data["overwrite"] = true, result.Overwrite
			if call.Path == "mupdftools run-script" {
				data["pending_checks"] = provider.PendingWriteWith(call.Printer, result.Overwrite, provider.PendingCheck{
					ID:      "script.execution",
					Message: call.Printer.T("mupdftools.pending.script_execution"),
				})
			} else {
				data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
			}
			provider.PrintLine(call, call.Printer.T("mupdftools.text.planned", shown))
			return contract.Outcome{Data: data}
		}
		data["bytes_written"] = result.Bytes
		if call.Path == "mupdftools run-script" {
			data["printed"] = result.Printed
		}
		if result.Printed != "" {
			provider.PrintLine(call, result.Printed)
		}
		shown["Size"] = call.Printer.Size(result.Bytes)
		provider.PrintLine(call, call.Printer.T("mupdftools.text.wrote", shown))
		return contract.Outcome{Data: data}
	}
}

// at returns the target with the path of argument i.
func at(in *input, to client.Target, i int) client.Target {
	to.Path = in.arg(i)
	return to
}

func renderPage(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	page, resolution := in.number("page", 1, 1, maxPage), in.number("resolution", 150, 1, 1200)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.RenderPage(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("format", "png"), page, resolution)
}

func drawSVG(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	page := in.number("page", 1, 1, maxPage)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.DrawSVG(ctx, in.Call, in.arg(0), at(in, to, 1), page)
}

func extractText(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.ExtractText(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("format", "text"), in.Flags["pages"])
}

func readScan(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	resolution := in.number("resolution", 300, 72, 1200)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.ReadScan(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("format", "text"), in.text("language", "eng"), in.Flags["pages"], resolution)
}

func convert(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Convert(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("format", "pdf"), in.Flags["pages"])
}

func tracePages(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Trace(ctx, in.Call, in.arg(0), at(in, to, 1), in.Flags["pages"])
}

func auditSize(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Audit(ctx, in.Call, in.arg(0), at(in, to, 1))
}

func clean(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	o := client.CleanOptions{
		Pages: in.Flags["pages"], Garbage: in.number("garbage", 0, 0, 4),
		Decompress: in.on("decompress"), Sanitize: in.on("sanitize"), ObjectStreams: in.on("object-streams"),
	}
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.Clean(ctx, in.Call, in.arg(0), at(in, to, 1), o)
}

func merge(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Merge(ctx, in.Call, in.Args[1:], at(in, to, 0))
}

func bake(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Bake(ctx, in.Call, in.arg(0), at(in, to, 1), in.on("keep-annotations"), in.on("keep-forms"))
}

func splitPoster(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	columns, rows, margin := in.number("columns", 2, 1, 20), in.number("rows", 2, 1, 20), in.margin(0)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.Poster(ctx, in.Call, in.arg(0), at(in, to, 1), columns, rows, margin)
}

func recolor(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Recolor(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("colorspace", "gray"))
}

func trim(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	margin := in.margin(-maxMargin)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.Trim(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("box", "MediaBox"), margin, in.on("exclude"))
}

func create(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Create(ctx, in.Call, in.Args[1:], at(in, to, 0))
}

func encrypt(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Encrypt(ctx, in.Call, in.arg(0), at(in, to, 1), in.text("method", "aes-256"), in.Flags["user-password-file"], in.Flags["owner-password-file"])
}

func decrypt(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Decrypt(ctx, in.Call, in.arg(0), at(in, to, 1), in.Flags["password-file"])
}

func sign(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.Sign(ctx, in.Call, in.arg(0), at(in, to, 1), in.Flags["certificate"], in.Flags["password-file"])
}

func clearSignatures(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.ClearSignatures(ctx, in.Call, in.arg(0), at(in, to, 1))
}

func extractResource(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	object := in.number("object", 0, 1, maxPage)
	if in.err != nil {
		return client.Written{}, in.err
	}
	return c.ExtractResource(ctx, in.Call, in.arg(0), at(in, to, 1), object)
}

func extractStream(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.ExtractStream(ctx, in.Call, in.arg(0), at(in, to, 1), in.Flags["object"])
}

func runScript(ctx context.Context, c client.Client, in *input, to client.Target) (client.Written, error) {
	return c.RunScript(ctx, in.Call, in.arg(0), at(in, to, 1), in.Args[2:])
}
