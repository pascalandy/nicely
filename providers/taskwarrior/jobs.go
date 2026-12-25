package taskwarrior

import (
	"context"
	"strconv"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func limit(call provider.Call) (int, error) {
	raw, given := call.Flags["limit"]
	if !given {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, &client.InvalidError{Hint: "limit", Detail: raw}
	}
	return n, nil
}

func report(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	n, err := limit(call)
	if err != nil {
		return nil, err
	}
	return api.Report(ctx, call, place(call), call.Args[0], call.Args[1:], n)
}

func export(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	n, err := limit(call)
	if err != nil {
		return nil, err
	}
	return api.Export(ctx, call, place(call), call.Args, n)
}

func count(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	n, err := api.Count(ctx, call, place(call), call.Args)
	return fields{"count": n}, err
}

func ids(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.IDs(ctx, call, place(call), call.Args)
	return fields{"ids": list, "count": len(list)}, err
}

func uuids(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.UUIDs(ctx, call, place(call), call.Args)
	return fields{"uuids": list, "count": len(list)}, err
}

func values(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Values(ctx, call, place(call), call.Args[0], call.Args[1:])
	return fields{"values": list, "count": len(list)}, err
}

func get(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Get(ctx, call, place(call), call.Args[0])
}

func info(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Details(ctx, call, place(call), call.Args)
}

// rows answers with the rows of a table, their number, and the sum of some columns.
func rows(list []client.Row, err error, sums ...string) (any, error) {
	data := fields{"rows": list, "count": len(list)}
	for _, key := range sums {
		sum := 0
		for _, r := range list {
			n, _ := r[key].(int)
			sum += n
		}
		data[key] = sum
	}
	return data, err
}

func projects(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Projects(ctx, call, place(call), call.Args)
	return rows(list, err)
}

func tags(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Tags(ctx, call, place(call), call.Args)
	return rows(list, err)
}

func summary(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Summary(ctx, call, place(call), call.Args)
	return rows(list, err)
}

func stats(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Stats(ctx, call, place(call), call.Args)
}

func period(call provider.Call) string {
	if by := call.Flags["by"]; by != "" {
		return map[string]string{"day": "daily", "week": "weekly", "month": "monthly", "year": "annual"}[by]
	}
	return "monthly"
}

func history(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.History(ctx, call, place(call), period(call), call.Args)
	return rows(list, err, "added", "completed", "deleted", "net")
}

func historyChart(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	chart, err := api.Bars(ctx, call, place(call), period(call), call.Args)
	return fields{"lines": chart.Lines, "periods": chart.Count}, err
}

func burndown(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	chart, err := api.Burndown(ctx, call, place(call), period(call), call.Args)
	return fields{"lines": chart.Lines, "scale": chart.Count}, err
}

func timesheet(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Timesheet(ctx, call, place(call), call.Args)
	done := 0
	for _, r := range list {
		if r["action"] == "completed" {
			done++
		}
	}
	return fields{"rows": list, "count": len(list), "completed": done, "started": len(list) - done}, err
}

func calendar(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	chart, err := api.Calendar(ctx, call, place(call), call.Args)
	return fields{"lines": chart.Lines, "months": chart.Count}, err
}

func calculate(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	v, err := api.Calculate(ctx, call, place(call), call.Args[0])
	data := fields{"value": v.Value}
	if v.Number != nil {
		data["number"] = *v.Number
	}
	return data, err
}

func check(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Check(ctx, call, place(call))
}

func reports(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Reports(ctx, call, place(call))
	return rows(list, err)
}

// optional gives the one argument that a caller can leave out.
func optional(call provider.Call) string {
	if len(call.Args) == 0 {
		return ""
	}
	return call.Args[0]
}

func columns(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Columns(ctx, call, place(call), optional(call))
	return rows(list, err)
}

func udas(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.UDAs(ctx, call, place(call))
	return rows(list, err)
}

func colors(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	if sample, given := call.Flags["sample"]; given {
		codes, err := api.ColorSample(ctx, call, place(call), sample)
		return fields{"codes": codes, "count": 1}, err
	}
	if on(call, "palette") {
		list, err := api.Palette(ctx, call, place(call))
		return fields{"lines": list, "count": len(list)}, err
	}
	list, err := api.Colors(ctx, call, place(call))
	return rows(list, err)
}

func configList(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Settings(ctx, call, place(call), optional(call))
	return fields{"settings": list, "count": len(list)}, err
}

func contextList(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Contexts(ctx, call, place(call))
	return fields{"contexts": list, "count": len(list)}, err
}

func contextShow(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	list, err := api.Contexts(ctx, call, place(call))
	for _, x := range list {
		if x.Active {
			return x, err
		}
	}
	return client.Context{}, err
}
