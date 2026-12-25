package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/pascalandy/nicely/sdk/contract"
)

// RescueRequest describes a new copy, a resumed copy, or a copy with simulated errors.
type RescueRequest struct {
	Input, Image, Map string
	Area
	// Domain is a map whose finished blocks limit the copy. TestMap is a map whose other blocks fail.
	Domain, TestMap string
	Retries         int64
	// FullSize makes the image as long as the input. Resume continues an image and its map.
	FullSize, Resume, DryRun bool
	Allowed                  []string
}

// Counts tells what a map says about the selected part of the input.
type Counts struct {
	Selected, Rescued, Bad, Pending int64
	BadAreas                        int
}

// Complete tells whether the whole selected part is in the image.
func (c Counts) Complete() bool { return c.Rescued == c.Selected }

// RescueResult reports a copy, or the plan of a dry run.
type RescueResult struct {
	Counts
	New, ImageBytes int64
	// A rescue has two outputs, so it can create one and replace the other.
	Creates, Replaces bool
}

func count(blocks []Block, selected []Range) Counts {
	bad := intersect(withStatus(blocks, "-"), selected)
	c := Counts{Selected: total(selected), Bad: total(bad), BadAreas: len(bad)}
	c.Rescued = total(intersect(withStatus(blocks, "+"), selected))
	c.Pending = c.Selected - c.Rescued - c.Bad
	return c
}

// rescue is a checked request.
type rescue struct {
	RescueRequest
	image, table target
	size         int64
	selected     []Range
	before       []Range
	// trusted is the part of the input that the domain calls good, or all of it.
	trusted []Range
	options []string
}

// Rescue copies the readable data of the input to the image, and saves what it did in the map.
func (c Client) Rescue(ctx context.Context, r RescueRequest) (RescueResult, error) {
	if err := c.ready(ctx); err != nil {
		return RescueResult{}, err
	}
	p, err := r.plan()
	if err != nil {
		return RescueResult{}, err
	}
	if r.Resume {
		if err := c.checkSaved(ctx, p); err != nil {
			return RescueResult{}, err
		}
	}
	res := RescueResult{
		Counts:  Counts{Selected: total(p.selected)},
		Creates: p.image.was == nil || p.table.was == nil, Replaces: p.image.was != nil || p.table.was != nil,
	}
	if r.DryRun {
		return res, nil
	}
	return res, c.rescue(ctx, p, &res)
}

func (r RescueRequest) plan() (*rescue, error) {
	p := &rescue{RescueRequest: r, options: r.options()}
	var err error
	if p.size, err = checkInput("input", r.Input); err != nil {
		return nil, err
	}
	area, err := r.within(p.size)
	if err != nil {
		var refusal *Refusal
		if errors.As(err, &refusal) && refusal.Code == CodeNothingToDo {
			refusal.Path = r.Input
		}
		return nil, err
	}
	p.selected, p.trusted = []Range{area}, []Range{{0, p.size}}
	if r.Retries < 0 || r.Retries > 10 {
		return nil, usage("retries", "--retries must be from 0 to 10")
	}
	if r.Retries > 0 {
		p.options = append(p.options, fmt.Sprintf("--retry-passes=%d", r.Retries))
	}
	inputs := []string{r.Input}
	for _, m := range []struct{ field, flag, path string }{{"domain", "--domain-mapfile=", r.Domain}, {"test-map", "--test-mode=", r.TestMap}} {
		if m.path == "" {
			continue
		}
		if err := p.limit(m.field, m.path); err != nil {
			return nil, err
		}
		// The path is a part of the option, so only a single hyphen, which means standard input, needs a folder.
		if m.path == "-" {
			m.path = "./-"
		}
		inputs, p.options = append(inputs, m.path), append(p.options, m.flag+m.path)
	}
	if full := p.size + r.shift(); r.FullSize && full > 0 {
		p.options = append(p.options, fmt.Sprintf("--extend-outfile=%d", full))
	}
	if err := checkDistinct([]string{r.Image, r.Map}, inputs...); err != nil {
		return nil, err
	}
	if r.Resume {
		if err := p.resume(); err != nil {
			return nil, err
		}
	}
	if p.image, err = newTarget(r.Image, r.Allowed); err != nil {
		return nil, err
	}
	p.table, err = newTarget(r.Map, r.Allowed)
	return p, err
}

// limit keeps only what a second map lets the copy read.
func (p *rescue) limit(field, path string) error {
	if _, err := checkInput(field, path); err != nil {
		return err
	}
	blocks, err := readMap(path)
	if err != nil {
		return err
	}
	finished := withStatus(blocks, "+")
	if len(intersect(p.selected, finished)) == 0 {
		return &Refusal{Code: CodeNothingToDo, Path: path}
	}
	if field == "test-map" {
		// The simulated input ends with its last good block.
		finished = []Range{{0, finished[len(finished)-1].End}}
	}
	p.selected = intersect(p.selected, finished)
	if field == "domain" {
		p.trusted = intersect(p.trusted, finished)
	}
	return nil
}

// resume checks that the image and the map belong to this input. ddrescue would trust a map that does not.
func (p *rescue) resume() error {
	size, err := checkInput("image", p.Image)
	if err != nil {
		return err
	}
	if _, err := checkInput("map", p.Map); err != nil {
		return err
	}
	blocks, err := readMap(p.Map)
	if err != nil {
		return err
	}
	p.before = withStatus(blocks, "+")
	if blocks[len(blocks)-1].End > p.size {
		return &Refusal{Code: CodeFilesMismatch, Path: p.Input}
	}
	return holds(p.Image, size, p.before, p.shift())
}

// checkSaved compares the data that the image already has with the input. ddrescue would mix two files without a message.
// A part that the input cannot give again counts as equal, so the good blocks of a second copy can complete the first.
func (c Client) checkSaved(ctx context.Context, p *rescue) error {
	input, err := os.Open(p.Input)
	if err != nil {
		return failed(err)
	}
	defer func() { _ = input.Close() }()
	image, err := os.Open(p.Image)
	if err != nil {
		return failed(err)
	}
	defer func() { _ = image.Close() }()
	for _, part := range intersect(p.before, p.trusted) {
		size := part.End - part.Start
		saved := io.NewSectionReader(image, part.Start+p.shift(), size)
		err := compare(stoppable{ctx, c, saved}, size, nil, []piece{copied(Range{0, size}, input, part.Start)})
		switch {
		case errors.Is(err, errDiffers):
			return &Refusal{Code: CodeFilesMismatch, Field: "content", Path: p.Input, Err: err}
		case typed(err):
			return err
		case err != nil:
			return failed(err)
		}
	}
	return nil
}

// holds refuses an image that cannot contain the given parts of the input.
func holds(image string, size int64, parts []Range, shift int64) error {
	if len(parts) > 0 && (parts[0].Start+shift < 0 || parts[len(parts)-1].End+shift > size) {
		return &Refusal{Code: CodeFilesMismatch, Path: image}
	}
	return nil
}

// rescue works on private files. The image gets its name first: an image newer than its map only costs a second copy.
func (c Client) rescue(ctx context.Context, p *rescue, res *RescueResult) error {
	var after []Block
	saved := false
	_, err := c.publish(ctx, p.table, func(table string) error {
		if p.Resume {
			if err := c.duplicate(ctx, p.Map, table); err != nil {
				return err
			}
		}
		var err error
		res.ImageBytes, err = c.publish(ctx, p.image, func(image string) error {
			if p.Resume {
				if err := c.duplicate(ctx, p.Image, image); err != nil {
					return err
				}
			}
			if err := c.run(ctx, p.options, p.Input, image, table); err != nil {
				return err
			}
			after, err = cleanMap(table)
			if err != nil {
				return err
			}
			res.Counts = count(after, p.selected)
			if !p.Resume && res.Rescued == 0 {
				return &Refusal{Code: CodeNothingRescued, Path: p.Input}
			}
			return nil
		}, func(r io.Reader) error { return p.verify(r, after, res) })
		saved = err == nil
		return err
	}, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if blocks, err := parseMap(data); err != nil || !reflect.DeepEqual(blocks, after) {
			return errors.New("the staged map changed")
		}
		return nil
	})
	var refusal *Refusal
	if saved && errors.As(err, &refusal) && refusal.Code == contract.ConfirmationRequired {
		// The image is already in place, so this is no longer a question before the work.
		refusal.Code = CodeOutputConflict
	}
	return err
}

// verify compares the image with the input for all new data, and with the old image for the rest.
func (p *rescue) verify(r io.Reader, after []Block, res *RescueResult) error {
	// The old image is the base of the comparison, so a change by another program must show first.
	if err := p.image.unchanged(); err != nil {
		return err
	}
	finished := withStatus(after, "+")
	added := subtract(finished, p.before)
	if len(subtract(p.before, finished)) != 0 || len(subtract(added, p.selected)) != 0 {
		return errors.New("the new map does not match the request")
	}
	res.New = total(added)
	input, err := os.Open(p.Input)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	var base io.ReaderAt
	size := int64(0)
	if p.Resume {
		old, err := os.Open(p.Image)
		if err != nil {
			return err
		}
		defer func() { _ = old.Close() }()
		base, size = old, p.image.was.Size()
	}
	var pieces []piece
	for _, part := range added {
		to := Range{part.Start + p.shift(), part.End + p.shift()}
		pieces, size = append(pieces, copied(to, input, part.Start)), max(size, to.End)
	}
	if p.FullSize {
		size = max(size, p.size+p.shift())
	}
	return compare(r, size, base, pieces)
}
