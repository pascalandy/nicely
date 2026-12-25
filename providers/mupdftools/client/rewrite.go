package client

import (
	"context"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// rewrite runs one mutool command that reads PDFs and writes one PDF.
func (c Client) rewrite(ctx context.Context, call provider.Call, inputs []string, to Target, plan func(session, []Document) (int, error), args func(stage string) []string, loose bool) (Written, error) {
	encrypted := loose
	return c.write(ctx, call, to, job{
		inputs: inputs, format: "pdf", need: session.readPDF, plan: plan, verify: verifyFor(&encrypted),
		make: func(s session, docs []Document, stage string, w *Written) error {
			for _, d := range docs {
				encrypted = encrypted || d.Encrypted
			}
			if _, err := s.run(inputs[0], args(stage)...); err != nil {
				return err
			}
			return s.reopen(stage, w)
		},
	})
}

// CleanOptions tunes a rewrite. Garbage is the number of -g flags.
type CleanOptions struct {
	Pages                               string
	Garbage                             int
	Decompress, Sanitize, ObjectStreams bool
}

// Clean rewrites or repairs a PDF, with all pages or some of them.
func (c Client) Clean(ctx context.Context, call provider.Call, input string, to Target, o CleanOptions) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, selected(o.Pages), func(stage string) []string {
		args := []string{"clean"}
		if o.Garbage > 0 {
			args = append(args, "-"+strings.Repeat("g", o.Garbage))
		}
		for flag, on := range map[string]bool{"-d": o.Decompress, "-s": o.Sanitize, "-Z": o.ObjectStreams} {
			if on {
				args = append(args, flag)
			}
		}
		return append(append(args, fileArg(input), stage), pageArgs(o.Pages)...)
	}, o.ObjectStreams)
}

// Merge joins the pages of several PDFs in order.
func (c Client) Merge(ctx context.Context, call provider.Call, inputs []string, to Target) (Written, error) {
	return c.rewrite(ctx, call, inputs, to, allPages, func(stage string) []string {
		args := []string{"merge", "-o", stage}
		for _, path := range inputs {
			args = append(args, fileArg(path))
		}
		return args
	}, false)
}

// Bake draws annotations and form fields into the pages.
func (c Client) Bake(ctx context.Context, call provider.Call, input string, to Target, keepAnnotations, keepForms bool) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, allPages, func(stage string) []string {
		args := []string{"bake"}
		if keepAnnotations {
			args = append(args, "-A")
		}
		if keepForms {
			args = append(args, "-F")
		}
		return append(args, fileArg(input), stage)
	}, true)
}

// Poster splits each page into tiles.
func (c Client) Poster(ctx context.Context, call provider.Call, input string, to Target, columns, rows int, margin string) (Written, error) {
	tiles := func(_ session, docs []Document) (int, error) { return docs[0].Pages * columns * rows, nil }
	return c.rewrite(ctx, call, []string{input}, to, tiles, func(stage string) []string {
		return []string{"poster", "-x", strconv.Itoa(columns), "-y", strconv.Itoa(rows), "-m", margin, fileArg(input), stage}
	}, false)
}

// Recolor changes the color space of a PDF. mutool keeps the object streams of its input.
func (c Client) Recolor(ctx context.Context, call provider.Call, input string, to Target, space string) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, allPages, func(stage string) []string {
		return []string{"recolor", "-c", space, "-o", stage, fileArg(input)}
	}, true)
}

// Trim removes the content outside a page box, or inside it.
func (c Client) Trim(ctx context.Context, call provider.Call, input string, to Target, box, margin string, exclude bool) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, allPages, func(stage string) []string {
		args := []string{"trim", "-b", box, "-m", margin}
		if exclude {
			args = append(args, "-e")
		}
		return append(args, "-o", stage, fileArg(input))
	}, false)
}

// Create makes a PDF with one page per content file.
func (c Client) Create(ctx context.Context, call provider.Call, pages []string, to Target) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: pages, format: "pdf", verify: verifyPDF,
		plan: func(session, []Document) (int, error) { return len(pages), nil },
		make: func(s session, _ []Document, stage string, w *Written) error {
			args := []string{"create", "-o", stage}
			for _, path := range pages {
				args = append(args, fileArg(path))
			}
			if _, err := s.run(pages[0], args...); err != nil {
				return err
			}
			return s.reopen(stage, w)
		},
	})
}
