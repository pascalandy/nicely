package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Request describes one conversion, with its filters.
type Request struct {
	Inputs                     []string
	From, FromStyle            string
	InputOptions               []string
	Output                     string
	To, ToStyle                string
	OutputOptions              []string
	Data                       string
	Steps                      []string
	ShortNames, AllowLoss, Dry bool
	Consent                    Consent
}

// Result reports the data before and after the filters, and the files that hold it.
type Result struct {
	Read, Written Counts
	Lost          int
	// LostAltitudes and LostTimes count the points whose altitude or time the output does not hold.
	LostAltitudes, LostTimes int
	// Verified means that gpsbabel read the output again. It cannot read some formats.
	Verified        bool
	Format          string
	Outputs         []string
	Replaces, Bytes int64
	Messages        []string
}

// side is one end of a conversion: a format with its checked options.
type side struct {
	Format
	spec string
	// style and split mark an output that gpsbabel cannot read again.
	style, split bool
}

// newSide checks a format with its options, or a style file.
func newSide(w *work, name, style, path string, options []string, formats []Format, reading bool) (side, error) {
	field, optionField, styleName := "to", "output-option", "output.style"
	if reading {
		field, optionField, styleName = "from", "input-option", "input.style"
	}
	if style != "" {
		if name != "" || len(options) > 0 {
			return side{}, usage(field, "a style file replaces the format and its options")
		}
		if err := checkInput(field, style); err != nil {
			return side{}, err
		}
		data, err := os.ReadFile(style)
		if err == nil {
			err = os.WriteFile(w.path(styleName), data, 0o600)
		}
		if err != nil {
			return side{}, failed(err)
		}
		return side{Format: Format{Name: "xcsv", Writes: kinds[:1]}, spec: "xcsv,style=" + w.path(styleName), style: true}, nil
	}
	f, err := choose(field, name, path, formats, reading)
	if err != nil {
		return side{}, err
	}
	s := side{Format: f, spec: f.Name}
	seen := []string{}
	for _, option := range options {
		name, value, _ := strings.Cut(option, "=")
		if slices.Contains(seen, name) {
			return s, usage(optionField, fmt.Sprintf("the option %.60q appears twice", name))
		}
		if _, err := checkOption(optionField, "the format "+f.Name, name, value, f.Options); err != nil {
			return s, err
		}
		seen = append(seen, name)
		s.split = s.split || name == "splitoutput" && boolean[value]
		s.spec += "," + strings.TrimSuffix(option, "=")
	}
	return s, nil
}

// selection gives the flags that read a kind of data, and the filter that drops the other kinds.
// Some readers ignore the flags, so only the filter makes the choice sure.
func selection(data string, inputs []side) (flags, drop []string) {
	all := []string{"-w", "-t", "-r"}
	if data != "" && data != "all" {
		i := slices.Index(kinds, data)
		others := slices.Delete(slices.Clone(kinds), i, i+1)
		return all[i : i+1], []string{"-x", "nuketypes," + strings.Join(others, ",")}
	}
	for _, in := range inputs {
		// This reader takes only one kind at a time, and takes a track when it can choose.
		if in.Name == "unicsv" {
			return all[:1], nil
		}
	}
	return all, nil
}

// reading holds the arguments that load the selected data, and what they give.
type reading struct {
	args    []string
	counts  Counts
	formats []Format
}

// read loads the inputs once, to check and count them.
func (c Client) read(ctx context.Context, w *work, r Request, keep int) (reading, error) {
	var in reading
	var err error
	if in.formats, err = c.Formats(ctx); err != nil {
		return in, err
	}
	var sides []side
	for _, input := range r.Inputs {
		if err := checkInput("input", input); err != nil {
			return in, err
		}
		s, err := newSide(w, r.From, r.FromStyle, input, r.InputOptions, in.formats, true)
		if err != nil {
			return in, err
		}
		if s.Name == "shape" {
			if err := checkShape(input); err != nil {
				return in, err
			}
		}
		sides = append(sides, s)
		in.args = append(in.args, "-i", s.spec, "-f", platform.FileArg(input))
	}
	flags, drop := selection(r.Data, sides)
	in.args = append(in.args, drop...)
	path := strings.Join(r.Inputs, ", ")
	args := slices.Concat(flags, in.args, []string{"-o", "gpx,gpxver=1.1", "-F", w.path("read.gpx")})
	w.limit = readLimit(r.Inputs)
	err = c.run(ctx, w, CodeInvalidInput, path, args...)
	w.limit = 0
	if err != nil {
		return in, err
	}
	if in.counts, err = readGPX(w.path("read.gpx"), keep); err != nil {
		return in, err
	}
	k := in.counts
	switch {
	case k.Total() == 0:
		return in, &Refusal{Code: CodeNoData, Path: path, Err: w.detail()}
	case k.South == 0 && k.North == 0 && k.West == 0 && k.East == 0:
		return in, &Refusal{Code: CodeInvalidInput, Path: path, Err: errors.New("every point lies at 0, 0")}
	}
	return in, nil
}

// Convert reads files, applies filters, and writes the result. A dry run does the same work in a private folder.
func (c Client) Convert(ctx context.Context, r Request) (Result, error) {
	var res Result
	if _, err := c.ready(ctx); err != nil {
		return res, err
	}
	t := newTarget(r.Output, r.Consent, r.Dry)
	w, err := newWork()
	if err != nil {
		return res, err
	}
	defer w.close()
	in, err := c.read(ctx, w, r, 0)
	if err != nil {
		return res, err
	}
	res.Read, res.Written = in.counts, in.counts
	out, err := newSide(w, r.To, r.ToStyle, r.Output, r.OutputOptions, in.formats, false)
	if err != nil {
		return res, err
	}
	res.Format = out.Name
	inputs := slices.Clone(r.Inputs)
	flags := in.counts.flags()
	if len(r.Steps) > 0 {
		filters, err := c.Filters(ctx)
		if err != nil {
			return res, err
		}
		steps, files, err := parseSteps(w, r.Steps, filters)
		if err != nil {
			return res, err
		}
		inputs = append(inputs, files...)
		in.args = append(in.args, steps...)
		args := slices.Concat(flags, in.args, []string{"-o", "gpx,gpxver=1.1", "-F", w.path("filtered.gpx")})
		if err := c.run(ctx, w, CodeFilterRefused, "", args...); err != nil {
			return res, err
		}
		if res.Written, err = readGPX(w.path("filtered.gpx"), 0); err != nil {
			return res, err
		}
		if res.Written.Total() == 0 {
			return res, &Refusal{Code: CodeEmptyResult, Err: w.detail()}
		}
		for _, flag := range res.Written.flags() {
			if !slices.Contains(flags, flag) {
				flags = append(flags, flag)
			}
		}
	}
	files, err := c.produce(ctx, w, r, out, flags, in.args)
	if err != nil {
		return res, err
	}
	res.Messages = w.messages
	if err := c.verify(ctx, w, r, out, flags, files, &res); err != nil {
		return res, err
	}
	for _, style := range []string{r.FromStyle, r.ToStyle} {
		if style != "" {
			inputs = append(inputs, style)
		}
	}
	if res.Replaces, err = t.check(files, inputs); err != nil {
		return res, err
	}
	for _, f := range files {
		res.Outputs = append(res.Outputs, f.to)
	}
	if !r.Dry {
		res.Bytes, err = t.publish(files)
	}
	return res, err
}

// produce writes the output in the private folder. One call can give several files.
func (c Client) produce(ctx context.Context, w *work, r Request, out side, flags, args []string) ([]file, error) {
	dir, name := filepath.Split(r.Output)
	if name == "" || name == "." || name == ".." || strings.IndexByte(name, 0) >= 0 {
		return nil, usage("output", "the output needs a file name")
	}
	if err := os.Mkdir(w.path("out"), 0o700); err != nil {
		return nil, failed(err)
	}
	var first []string
	if r.ShortNames {
		first = []string{"-s"}
	}
	all := slices.Concat(first, flags, args, []string{"-o", out.spec, "-F", w.path("out/" + name)})
	if err := c.run(ctx, w, CodeOutputRefused, r.Output, all...); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(w.path("out"))
	if err != nil {
		return nil, failed(err)
	}
	var files []file
	size := int64(0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil, failed(errors.New("gpsbabel wrote an unknown kind of output"))
		}
		if info.Size() == 0 {
			continue
		}
		size += info.Size()
		files = append(files, file{w.path("out/" + entry.Name()), dir + entry.Name()})
	}
	if size == 0 {
		return nil, &Refusal{Code: CodeOutputRefused, Path: r.Output, Err: fmt.Errorf("the format %s holds none of this data. %w", out.Name, w.detail())}
	}
	return files, nil
}
