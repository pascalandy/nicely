package mediainfo

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func request(call provider.Call) client.Request {
	f := call.Flags
	r := client.Request{
		Verb: strings.TrimPrefix(call.Path, "mediainfo "), Input: call.Args[0], Output: call.Args[1],
		Speed: f["parse-speed"], DryRun: f["dry-run"] == "true", Force: f["force"] == "true",
	}
	r.Format = cmp.Or(f["format"], map[string]string{"report": "text", "trace": "text", "graph": "svg"}[r.Verb])
	// A value that is no number gives 0, which the client refuses.
	r.Index, _ = strconv.Atoi(cmp.Or(f["index"], "1"))
	r.Program, _ = strconv.Atoi(f["program"])
	return r
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), newClient()
	res, err := api.Write(ctx, call, r)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !r.DryRun && !r.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Write(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"output": r.Output, "blocked_references": res.BlockedReferences,
		"truncated": res.Truncated, "conformance_errors": res.ConformanceErrors,
	}
	sayTruncated(call, res.Media)
	switch r.Verb {
	case "report", "graph", "trace":
		data["format"] = r.Format
		if r.Verb == "graph" {
			data["node_count"] = res.Nodes
		}
	case "cover":
		data["index"], data["cover_count"], data["media_type"] = r.Index, res.Covers, res.CoverType
	case "program":
		data["program"] = r.Program
	}
	if r.DryRun {
		pending := provider.PendingWrite(call.Printer, res.Replaces)
		if r.Verb == "program" {
			pending = append(pending, provider.PendingCheck{ID: "program.packets", Message: call.Printer.T("mediainfo.pending.packets")})
		}
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, pending
		say(call, "plan", fields{"Output": provider.Display(r.Output)})
		return contract.Outcome{Data: data}
	}
	data["bytes_written"] = res.Bytes
	if r.Verb == "program" {
		data["packets"], data["skipped_packets"] = res.Packets, res.Skipped
	}
	say(call, "done", fields{"Output": provider.Display(r.Output), "Size": call.Printer.Size(res.Bytes)})
	return contract.Outcome{Data: data}
}
