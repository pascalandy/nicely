package ddrescue

import (
	"context"

	"github.com/pascalandy/nicely/providers/ddrescue/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func handleGenerate(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.GenerateRequest{Input: arg(call, 0), Image: arg(call, 1), Map: arg(call, 2), DryRun: dryRun(call)}
	var err error
	if r.Area, err = area(call); err != nil {
		return fail(call, err)
	}
	var res client.GenerateResult
	if out := confirm(ctx, call, []string{r.Map}, func(allowed []string) error {
		r.Allowed = allowed
		res, err = newClient(call).Generate(ctx, r)
		return err
	}); out != nil {
		return *out
	}
	data := fields{"input": r.Input, "image": r.Image, "map": r.Map, "selected_bytes": res.Selected}
	text := fields{"Image": provider.Display(r.Image), "Map": provider.Display(r.Map), "Rescued": call.Printer.Size(res.Rescued), "Selected": call.Printer.Size(res.Selected)}
	if r.DryRun {
		return planned(call, call.Printer.T("ddrescue.text.generate_plan", text), !res.Replaces, res.Replaces, data)
	}
	addCounts(data, res.Counts)
	provider.PrintLine(call, call.Printer.T("ddrescue.text.generate_done", text))
	return contract.Outcome{Data: data}
}

func handleFill(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.FillRequest{
		Image: arg(call, 0), Map: arg(call, 1), Data: arg(call, 2), Output: arg(call, 3),
		Statuses: call.Lists["status"], Location: call.Flags["location"] == "true", DryRun: dryRun(call),
	}
	var err error
	if r.Area, err = area(call); err != nil {
		return fail(call, err)
	}
	var res client.FillResult
	if out := confirm(ctx, call, []string{r.Output}, func(allowed []string) error {
		r.Allowed = allowed
		res, err = newClient(call).Fill(ctx, r)
		return err
	}); out != nil {
		return *out
	}
	data := fields{"image": r.Image, "map": r.Map, "data": r.Data, "output": r.Output, "location": r.Location, "filled_bytes": res.Filled, "filled_blocks": res.Blocks, "unmapped_bytes": res.Unmapped}
	text := fields{"Image": provider.Display(r.Image), "Output": provider.Display(r.Output), "Filled": call.Printer.Size(res.Filled), "Blocks": res.Blocks}
	note := ""
	if res.Unmapped > 0 {
		note = "\n" + call.Printer.T("ddrescue.text.fill_unmapped", fields{"Size": call.Printer.Size(res.Unmapped)})
	}
	if r.DryRun {
		return planned(call, call.Printer.T("ddrescue.text.fill_plan", text)+note, !res.Replaces, res.Replaces, data)
	}
	data["bytes_written"] = res.Bytes
	provider.PrintLine(call, call.Printer.T("ddrescue.text.fill_done", text)+note)
	return contract.Outcome{Data: data}
}

func handleWithin(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.WithinRequest{Input: arg(call, 0), Output: arg(call, 1), DryRun: dryRun(call)}
	var err error
	if r.Area, err = area(call); err != nil {
		return fail(call, err)
	}
	var res client.WithinResult
	if out := confirm(ctx, call, []string{r.Output}, func(allowed []string) error {
		r.Allowed = allowed
		res, err = newClient(call).CopyWithin(ctx, r)
		return err
	}); out != nil {
		return *out
	}
	data := fields{"input": r.Input, "output": r.Output, "position": r.Position, "output_position": r.OutputPosition, "copied_bytes": res.Copied}
	text := fields{"Input": provider.Display(r.Input), "Output": provider.Display(r.Output), "Copied": call.Printer.Size(res.Copied), "Position": r.OutputPosition}
	if r.DryRun {
		return planned(call, call.Printer.T("ddrescue.text.within_plan", text), !res.Replaces, res.Replaces, data)
	}
	data["bytes_written"] = res.Bytes
	provider.PrintLine(call, call.Printer.T("ddrescue.text.within_done", text))
	return contract.Outcome{Data: data}
}
