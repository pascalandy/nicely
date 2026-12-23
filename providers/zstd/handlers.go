package zstd

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/zstd/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func handleCompress(ctx context.Context, call provider.Call) contract.Outcome {
	level, err := parseLevel(call)
	if err != nil {
		return mapError(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	req := client.CompressRequest{
		Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Level: level, Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Compress(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Compress(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("zstd.text.compress_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": res.Input, "output": res.Output,
			"overwrite": res.Overwrite, "level": res.Level,
			"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("zstd.text.compress_done", fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "output": res.Output, "bytes_written": res.BytesWritten, "level": res.Level,
	}}
}

func handleDecompress(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.DecompressRequest{
		Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Decompress(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Decompress(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("zstd.text.decompress_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": res.Input, "output": res.Output,
			"overwrite": res.Overwrite, "pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("zstd.text.decompress_done", fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "output": res.Output, "bytes_written": res.BytesWritten,
	}}
}

func handleTest(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Test(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("zstd.text.test_ok", fields{"Input": provider.Display(res.Input)}))
	return contract.Outcome{Data: fields{"input": res.Input, "valid": res.Valid}}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().List(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	if res.UncompressedSizeKnown {
		provider.PrintLine(call, call.Printer.T("zstd.text.list_ok", fields{
			"Input": provider.Display(res.Input), "Frames": res.Frames,
			"Compressed": call.Printer.Size(res.CompressedBytes), "Uncompressed": call.Printer.Size(res.UncompressedBytes),
		}))
	} else {
		provider.PrintLine(call, call.Printer.T("zstd.text.list_unknown", fields{
			"Input": provider.Display(res.Input), "Frames": res.Frames, "Compressed": call.Printer.Size(res.CompressedBytes),
		}))
	}
	return contract.Outcome{Data: fields{
		"input": res.Input, "frames": res.Frames,
		"compressed_bytes": res.CompressedBytes, "uncompressed_bytes": res.UncompressedBytes,
		"uncompressed_size_known": res.UncompressedSizeKnown,
	}}
}

func handleTrain(ctx context.Context, call provider.Call) contract.Outcome {
	maxDict, err := parseMaxDict(call)
	if err != nil {
		return mapError(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	var inputs []string
	if len(call.Args) > 1 {
		inputs = call.Args[1:]
	}
	req := client.TrainRequest{
		Output: argAt(call.Args, 0), Inputs: inputs,
		MaxDict: maxDict, Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Train(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Train(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("zstd.text.train_dry_run", fields{"Output": provider.Display(res.Output), "Samples": res.SampleCount}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "output": res.Output, "overwrite": res.Overwrite,
			"sample_count": res.SampleCount, "maxdict": res.MaxDict,
			"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("zstd.text.train_done", fields{
		"Output": provider.Display(res.Output), "Samples": res.SampleCount, "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"output": res.Output, "bytes_written": res.BytesWritten,
		"sample_count": res.SampleCount, "maxdict": res.MaxDict,
	}}
}

func handleBenchmark(ctx context.Context, call provider.Call) contract.Outcome {
	level, err := parseLevel(call)
	if err != nil {
		return mapError(call, err)
	}
	res, err := newClient().Benchmark(ctx, call, argAt(call.Args, 0), level)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("zstd.text.benchmark_ok", fields{
		"Input": provider.Display(res.Input), "Level": res.Level, "Report": res.Report,
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "level": res.Level, "report": res.Report,
	}}
}
