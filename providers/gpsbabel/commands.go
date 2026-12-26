package gpsbabel

import (
	"context"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func request(call provider.Call) client.Request {
	return client.Request{
		Inputs: []string{arg(call, 0)}, Output: arg(call, 1), From: call.Flags["from"], FromStyle: call.Flags["from-style"],
		To: call.Flags["to"], ToStyle: call.Flags["to-style"], InputOptions: call.Lists["input-option"], OutputOptions: call.Lists["output-option"],
		Data: call.Flags["data"], ShortNames: call.Flags["short-names"] == "true", AllowLoss: call.Flags["allow-loss"] == "true", Dry: dryRun(call),
	}
}

func handleConvert(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(call)
	switch call.Path {
	case "gpsbabel merge":
		if len(call.Args) < 3 {
			return fail(call, &client.Refusal{Code: contract.UsageInvalid, Field: "input", Err: errors.New("merge needs two inputs or more")})
		}
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
	case "gpsbabel filter":
		if r.Steps = call.Lists["step"]; len(r.Steps) == 0 {
			return fail(call, &client.Refusal{Code: contract.UsageInvalid, Field: "step", Err: errors.New("filter needs a --step")})
		}
	}
	c := newClient(call)
	c.Input = r.Inputs[0]
	var res client.Result
	if out := confirm(ctx, call, func(allowed []string) error {
		var err error
		r.Allowed = allowed
		res, err = c.Convert(ctx, r)
		return err
	}); out != nil {
		return *out
	}
	data := fields{"inputs": r.Inputs, "outputs": res.Outputs, "format": res.Format, "lost_points": res.Lost, "verified": res.Verified, "messages": res.Messages, "message_count": len(res.Messages)}
	counts(data, "read_", res.Read)
	counts(data, "", res.Written)
	names := make([]string, 0, len(res.Outputs))
	for _, path := range res.Outputs {
		names = append(names, provider.Display(path))
	}
	text := fields{
		"Outputs": strings.Join(names, ", "), "Format": res.Format, "Read": res.Read.Total(), "Lost": res.Lost,
		"Waypoints": res.Written.Waypoints, "RoutePoints": res.Written.RoutePoints, "TrackPoints": res.Written.TrackPoints,
	}
	if res.Lost > 0 {
		provider.PrintLine(call, call.Printer.T("gpsbabel.text.lost", text))
	}
	return finish(call, "convert", text, data, len(res.Outputs), res.Replaces, res.Bytes)
}

func counts(data fields, prefix string, c client.Counts) {
	data[prefix+"waypoints"], data[prefix+"routes"], data[prefix+"route_points"] = c.Waypoints, c.Routes, c.RoutePoints
	data[prefix+"tracks"], data[prefix+"track_points"] = c.Tracks, c.TrackPoints
}

func handleShow(ctx context.Context, call provider.Call) contract.Outcome {
	limit, err := integer(call, "limit", 100, 0, 10000)
	if err != nil {
		return fail(call, err)
	}
	found, messages, err := newClient(call).Show(ctx, request(call), int(limit))
	if err != nil {
		return fail(call, err)
	}
	data := fields{
		"input": arg(call, 0), "points": found.Points, "listed": len(found.Points), "total_points": found.Total(), "messages": messages, "message_count": len(messages),
		"south": found.South, "north": found.North, "west": found.West, "east": found.East,
	}
	counts(data, "", found)
	provider.PrintLine(call, call.Printer.T("gpsbabel.text.show", fields{
		"Input": provider.Display(arg(call, 0)), "Waypoints": found.Waypoints, "Routes": found.Routes, "RoutePoints": found.RoutePoints, "Tracks": found.Tracks, "TrackPoints": found.TrackPoints,
	}))
	for _, p := range found.Points {
		provider.PrintLine(call, call.Printer.T("gpsbabel.text.point", place(p, fields{"Name": provider.Display(p.Name), "Time": p.Time})))
	}
	return contract.Outcome{Data: data}
}

func place(p client.Point, text fields) fields {
	text["Latitude"], text["Longitude"] = p.Latitude, p.Longitude
	return text
}

func handleTagPhoto(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.PhotoRequest{Photo: arg(call, 0), Data: arg(call, 1), Output: arg(call, 2), From: call.Flags["from"], Name: call.Flags["name"], Offset: call.Flags["offset"], Dry: dryRun(call)}
	var err error
	if r.Frame, err = integer(call, "frame", 10, 0, 86400); err != nil {
		return fail(call, err)
	}
	return position(ctx, call, "photo", fields{"photo": r.Photo, "data": r.Data}, r.Photo, r.Output, func(allowed []string) (client.Place, error) {
		r.Allowed = allowed
		return newClient(call).TagPhoto(ctx, r)
	})
}

func handleLastPosition(ctx context.Context, call provider.Call) contract.Outcome {
	input, output := arg(call, 0), arg(call, 1)
	return position(ctx, call, "last", fields{"input": input}, input, output, func(allowed []string) (client.Place, error) {
		return newClient(call).LastPosition(ctx, input, output, dryRun(call), allowed)
	})
}

// position answers for a command that writes one file about one place.
func position(ctx context.Context, call provider.Call, id string, data fields, input, output string, do func([]string) (client.Place, error)) contract.Outcome {
	var res client.Place
	if out := confirm(ctx, call, func(allowed []string) error {
		var err error
		res, err = do(allowed)
		return err
	}); out != nil {
		return *out
	}
	data["output"], data["latitude"], data["longitude"], data["points_read"] = output, res.Latitude, res.Longitude, res.Points
	text := place(res.Point, fields{"Input": provider.Display(input), "Output": provider.Display(output)})
	return finish(call, id, text, data, 1, res.Replaces, res.Bytes)
}

func handleFormats(ctx context.Context, call provider.Call) contract.Outcome {
	formats, err := newClient(call).Formats(ctx)
	if err != nil {
		return fail(call, err)
	}
	found := []client.Format{}
	for _, f := range formats {
		if name := arg(call, 0); name != "" && name != f.Name {
			continue
		}
		found = append(found, f)
		provider.PrintLine(call, call.Printer.T("gpsbabel.text.format", fields{"Name": f.Name, "Description": f.Description, "Reads": strings.Join(f.Reads, "+"), "Writes": strings.Join(f.Writes, "+")}))
		options(call, f.Options)
	}
	if len(found) == 0 {
		return fail(call, &client.Refusal{Code: contract.UsageInvalid, Field: "format", Err: errors.New("no name in the list matches")})
	}
	return contract.Outcome{Data: fields{"formats": found, "format_count": len(found)}}
}

func handleFilters(ctx context.Context, call provider.Call) contract.Outcome {
	filters, err := newClient(call).Filters(ctx)
	if err != nil {
		return fail(call, err)
	}
	found := []client.Filter{}
	for _, f := range filters {
		if name := arg(call, 0); name != "" && name != f.Name {
			continue
		}
		found = append(found, f)
		provider.PrintLine(call, call.Printer.T("gpsbabel.text.filter", fields{"Name": f.Name, "Description": f.Description}))
		options(call, f.Options)
	}
	if len(found) == 0 {
		return fail(call, &client.Refusal{Code: contract.UsageInvalid, Field: "format", Err: errors.New("no name in the list matches")})
	}
	return contract.Outcome{Data: fields{"filters": found, "filter_count": len(found)}}
}

// options prints the options of one named format or filter.
func options(call provider.Call, list []client.Option) {
	if arg(call, 0) == "" {
		return
	}
	for _, o := range list {
		provider.PrintLine(call, call.Printer.T("gpsbabel.text.option", fields{"Name": o.Name, "Type": o.Type, "Description": o.Description}))
	}
}
