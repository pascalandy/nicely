package client

import (
	"context"
	"io"
	"os"
)

// WithinRequest describes a copy of a file in which a part also stands at another place.
type WithinRequest struct {
	Input, Output string
	Area
	DryRun  bool
	Allowed []string
}

// WithinResult reports the new file, or the plan of a dry run.
type WithinResult struct {
	Copied, Bytes int64
	Replaces      bool
}

// CopyWithin writes a new file. The input does not change.
func (c Client) CopyWithin(ctx context.Context, r WithinRequest) (WithinResult, error) {
	var res WithinResult
	if err := c.ready(ctx); err != nil {
		return res, err
	}
	size, err := checkInput("input", r.Input)
	if err != nil {
		return res, err
	}
	if size == 0 {
		return res, &Refusal{Code: CodeNothingToDo, Path: r.Input}
	}
	area, err := r.within(size)
	if err != nil {
		return res, err
	}
	if r.OutputPosition < 0 || r.shift() == 0 {
		return res, usage("output_position", "--output-position must be another position than --position")
	}
	if err := checkDistinct([]string{r.Output}, r.Input); err != nil {
		return res, err
	}
	output, err := newTarget(r.Output, r.Allowed)
	if err != nil {
		return res, err
	}
	res = WithinResult{Copied: area.End - area.Start, Replaces: output.was != nil}
	if r.DryRun {
		return res, nil
	}
	options := append([]string{"--same-file"}, r.options()...)
	if r.shift() > 0 {
		// From the end, an overlap is read before it is written.
		options = append(options, "--reverse")
	}
	res.Bytes, err = c.publish(ctx, output, func(stage string) error {
		if err := c.duplicate(ctx, r.Input, stage); err != nil {
			return err
		}
		return c.run(ctx, options, stage, stage, stage+".map")
	}, func(file io.Reader) error {
		input, err := os.Open(r.Input)
		if err != nil {
			return err
		}
		defer func() { _ = input.Close() }()
		to := Range{area.Start + r.shift(), area.End + r.shift()}
		return compare(file, max(size, to.End), input, []piece{copied(to, input, area.Start)})
	})
	return res, err
}
