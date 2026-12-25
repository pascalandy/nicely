package client

import (
	"context"
	"errors"
	"io"
	"os"
)

// GenerateRequest describes a map to make from an input and its partial copy.
type GenerateRequest struct {
	Input, Image, Map string
	Area
	DryRun  bool
	Allowed []string
}

// GenerateResult reports a new map, or the plan of a dry run.
type GenerateResult struct {
	Counts
	Replaces bool
}

// Generate makes the map of a partial copy. It takes each sector of zeros as not rescued.
func (c Client) Generate(ctx context.Context, r GenerateRequest) (GenerateResult, error) {
	var res GenerateResult
	if err := c.ready(ctx); err != nil {
		return res, err
	}
	size, err := checkInput("input", r.Input)
	if err != nil {
		return res, err
	}
	image, err := checkInput("image", r.Image)
	if err != nil {
		return res, err
	}
	if size == 0 || image == 0 {
		path := r.Image
		if size == 0 {
			path = r.Input
		}
		return res, &Refusal{Code: CodeNothingToDo, Path: path}
	}
	area, err := r.within(size)
	if err != nil {
		return res, err
	}
	if image > size+r.shift() {
		return res, &Refusal{Code: CodeFilesMismatch, Path: r.Image}
	}
	if err := checkDistinct([]string{r.Map}, r.Input, r.Image); err != nil {
		return res, err
	}
	table, err := newTarget(r.Map, r.Allowed)
	if err != nil {
		return res, err
	}
	selected := []Range{area}
	res = GenerateResult{Counts{Selected: total(selected)}, table.was != nil}
	if r.DryRun {
		return res, nil
	}
	var blocks []Block
	_, err = c.publish(ctx, table, func(stage string) error {
		if err := c.run(ctx, append([]string{"--generate-mode"}, r.options()...), r.Input, r.Image, stage); err != nil {
			return err
		}
		blocks, err = cleanMap(stage)
		return err
	}, func(file io.Reader) error {
		data, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		if again, err := parseMap(data); err != nil || len(again) != len(blocks) {
			return errors.New("the staged map changed")
		}
		return checkGenerated(ctx, c, r, blocks, area, image)
	})
	res.Counts = count(blocks, selected)
	return res, err
}

// checkGenerated proves that the map claims no data that the image lacks, and that it leaves out only zeros.
func checkGenerated(ctx context.Context, c Client, r GenerateRequest, blocks []Block, area Range, size int64) error {
	finished := withStatus(blocks, "+")
	if len(subtract(finished, []Range{area})) != 0 || holds(r.Image, size, finished, r.shift()) != nil {
		return errors.New("the new map does not match the partial copy")
	}
	image, err := os.Open(r.Image)
	if err != nil {
		return err
	}
	defer func() { _ = image.Close() }()
	for _, part := range intersect(withStatus(blocks, "?*/-"), []Range{area}) {
		from, to := part.Start+r.shift(), min(part.End+r.shift(), size)
		if from >= to {
			continue
		}
		if err := compare(stoppable{ctx, c, io.NewSectionReader(image, from, to-from)}, to-from, nil, nil); err != nil {
			return errors.Join(errors.New("the new map leaves out data of the partial copy"), err)
		}
	}
	return nil
}
