package client

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

// Statuses gives the character of each block status in a map.
var Statuses = map[string]byte{"untried": '?', "untrimmed": '*', "unscraped": '/', "bad": '-', "rescued": '+'}

// FillRequest describes a copy of an image whose blocks of some statuses hold other data.
type FillRequest struct {
	Image, Map, Data, Output string
	Area
	Statuses         []string
	Location, DryRun bool
	Allowed          []string
}

// FillResult reports the filled image, or the plan of a dry run.
type FillResult struct {
	Filled, Bytes int64
	// Unmapped is the size of the end of the image that the map does not describe.
	Unmapped int64
	Blocks   int
	Replaces bool
}

// Fill writes a new image. The image and the map of the user do not change.
func (c Client) Fill(ctx context.Context, r FillRequest) (FillResult, error) {
	var res FillResult
	if err := c.ready(ctx); err != nil {
		return res, err
	}
	statuses := ""
	for _, name := range r.Statuses {
		status, ok := Statuses[name]
		if !ok {
			return res, usage("status", "unknown --status value")
		}
		statuses += string(status)
	}
	if statuses == "" {
		return res, usage("status", "--status is missing")
	}
	size, err := checkInput("image", r.Image)
	if err != nil {
		return res, err
	}
	if _, err := checkInput("map", r.Map); err != nil {
		return res, err
	}
	if _, err := checkInput("data", r.Data); err != nil {
		return res, err
	}
	data, err := readFill(r.Data)
	if err != nil {
		return res, err
	}
	blocks, err := readMap(r.Map)
	if err != nil {
		return res, err
	}
	area, err := r.within(blocks[len(blocks)-1].End)
	if err != nil {
		return res, err
	}
	// Outside the area, the image can come from another offset, so only the area must fit.
	needed := intersect(withStatus(blocks, "+"+statuses), []Range{area})
	if err := holds(r.Image, size, needed, r.shift()); err != nil {
		return res, err
	}
	res.Unmapped = max(0, size-blocks[len(blocks)-1].End-r.shift())
	var pieces []piece
	for _, b := range blocks {
		if strings.IndexByte(statuses, b.Status) < 0 {
			continue
		}
		for _, part := range intersect([]Range{b.Range}, []Range{area}) {
			to := Range{part.Start + r.shift(), part.End + r.shift()}
			pieces = append(pieces, filled(to, data, r.Location, part.Start, b.Status))
			res.Filled += part.End - part.Start
		}
	}
	if res.Blocks = len(pieces); res.Blocks == 0 {
		return res, &Refusal{Code: CodeNothingToDo, Path: r.Map}
	}
	if err := checkDistinct([]string{r.Output}, r.Image, r.Map, r.Data); err != nil {
		return res, err
	}
	output, err := newTarget(r.Output, r.Allowed)
	if err != nil {
		return res, err
	}
	res.Replaces = output.was != nil
	if r.DryRun {
		return res, nil
	}
	if r.Location {
		statuses = "l" + statuses
	}
	res.Bytes, err = c.publish(ctx, output, func(stage string) error {
		if err := errors.Join(c.duplicate(ctx, r.Image, stage), c.duplicate(ctx, r.Map, stage+".map")); err != nil {
			return err
		}
		return c.run(ctx, append([]string{"--fill-mode=" + statuses}, r.options()...), r.Data, stage, stage+".map")
	}, func(file io.Reader) error {
		image, err := os.Open(r.Image)
		if err != nil {
			return err
		}
		defer func() { _ = image.Close() }()
		return compare(file, size, image, pieces)
	})
	return res, err
}

// readFill reads the part of the data file that ddrescue uses.
func readFill(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, failed(err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, chunk))
	if err != nil {
		return nil, failed(err)
	}
	if len(data) == 0 {
		return nil, &Refusal{Code: CodeNothingToDo, Path: path}
	}
	return data, nil
}
