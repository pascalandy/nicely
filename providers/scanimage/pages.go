package scanimage

import (
	"context"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/scanimage/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type work func(context.Context, provider.Call, client.Request) (client.Result, error)

// write runs a scan, and asks for each occupied output in a terminal.
func write(ctx context.Context, call provider.Call, r client.Request, run work) (client.Result, *contract.Outcome) {
	r.DryRun, r.Force, r.Format = call.Flags["dry-run"] == "true", call.Flags["force"] == "true", call.Flags["format"]
	if len(call.Args) > 0 {
		r.Output = call.Args[0]
	}
	res, err := run(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	var incomplete *client.IncompleteError
	if errors.As(err, &occupied) && !errors.As(err, &incomplete) && !r.DryRun {
		for _, path := range occupied.Paths {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return res, &denied
			}
		}
		r.Confirmed = occupied.Paths
		res, err = run(ctx, call, r)
	}
	if err != nil {
		out := failure(call, err)
		return res, &out
	}
	return res, nil
}

func plan(call provider.Call, res client.Result) fields {
	checks := append(provider.PendingWrite(call.Printer, res.Replaces),
		provider.PendingCheck{ID: "scanner.scan", Message: call.Printer.T("scanimage.pending.scan")})
	return fields{"dry_run": true, "overwrite": res.Replaces, "pending_checks": checks, "format": res.Format}
}

func saved(call provider.Call, p client.Page) fields {
	line(call, "saved", fields{"Output": strconv.Quote(p.Path), "Width": p.Width, "Height": p.Height, "Size": call.Printer.Size(p.Bytes)})
	return fields{"width": p.Width, "height": p.Height, "bits_per_pixel": p.Bits, "bytes_written": p.Bytes}
}

func scan(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 600)
	if err != nil {
		return failure(call, err)
	}
	res, problem := write(ctx, call, client.Request{Target: t}, api().Scan)
	if problem != nil {
		return *problem
	}
	var data fields
	page := res.Pages[0]
	if call.Flags["dry-run"] == "true" {
		data = plan(call, res)
		line(call, "plan", fields{"Output": strconv.Quote(page.Path)})
	} else {
		data = saved(call, page)
		data["format"] = res.Format
	}
	data["output"] = page.Path
	return contract.Outcome{Data: changes(call, data, res.Adjusted)}
}

func batch(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call, 3600)
	r := client.Request{Target: t}
	for _, n := range []struct {
		name                string
		into                *int
		fallback, low, high int
	}{{"count", &r.Count, 0, 1, client.MaxPages}, {"start", &r.Start, 1, 0, 1_000_000}, {"increment", &r.Increment, 1, 1, 1000}} {
		if err == nil {
			*n.into, err = number(call, n.name, n.fallback, n.low, n.high)
		}
	}
	if err == nil && (r.Count == 0) != (call.Flags["until-empty"] == "true") {
		err = &client.Error{Code: contract.UsageInvalid, Reason: "number", Value: "--count"}
	}
	if err != nil {
		return failure(call, err)
	}
	res, problem := write(ctx, call, r, api().Batch)
	if problem != nil && len(res.Pages) == 0 {
		return *problem
	}
	data, dry, outputs := fields{"format": res.Format, "feeder_empty": res.FeederEmpty}, call.Flags["dry-run"] == "true", []fields{}
	if dry {
		data = plan(call, res)
	}
	for _, p := range res.Pages {
		entry := fields{}
		if dry {
			line(call, "plan", fields{"Output": strconv.Quote(p.Path)})
		} else {
			entry = saved(call, p)
		}
		entry["path"], entry["page"] = p.Path, p.Number
		outputs = append(outputs, entry)
	}
	data["outputs"] = outputs
	if len(outputs) > 0 {
		data["pages"] = len(outputs)
	} else {
		line(call, "plan_empty", fields{"Output": strconv.Quote(call.Args[0])})
	}
	if res.FeederEmpty {
		line(call, "empty", nil)
	}
	out := contract.Outcome{Data: changes(call, data, res.Adjusted)}
	if problem != nil { // The saved pages stay in the answer beside the fault.
		out.Errors = problem.Errors
	}
	return out
}
