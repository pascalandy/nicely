package client

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/pdf"
	"github.com/pascalandy/nicely/sdk/provider"
)

// rewrite runs one mutool command that reads PDFs and writes one PDF.
func (c Client) rewrite(ctx context.Context, call provider.Call, inputs []string, to Target, plan func(session, []Document) (int, error), args func(stage string) []string) (Written, error) {
	return c.write(ctx, call, to, rewriting(inputs, plan, args))
}

func rewriting(inputs []string, plan func(session, []Document) (int, error), args func(stage string) []string) job {
	return job{
		inputs: inputs, format: "pdf", need: session.readPDF, plan: plan, verify: rewrittenPDF,
		make: func(s session, _ []Document, stage string, w *Written) error {
			// Some commands take an output name without .pdf for a page range.
			named := stage + ".pdf"
			ended, err := s.run(inputs[0], args(named)...)
			if err != nil {
				return err
			}
			w.Repaired = w.Repaired || strings.Contains(string(ended.Stderr), repairNote)
			if err := s.reopen(named, w); err != nil {
				return err
			}
			// stagedreplace: Both names are inside the private PDF stage.
			return os.Rename(named, stage)
		},
	}
}

// CleanOptions tunes a rewrite. Garbage is the number of -g flags.
type CleanOptions struct {
	Pages                               string
	Garbage                             int
	Decompress, Sanitize, ObjectStreams bool
}

// Clean rewrites or repairs a PDF, with all pages or some of them.
func (c Client) Clean(ctx context.Context, call provider.Call, input string, to Target, o CleanOptions) (Written, error) {
	j := rewriting([]string{input}, selected(o.Pages), func(stage string) []string {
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
	})
	j.repairs = true
	return c.write(ctx, call, to, j)
}

// Merge joins the pages of several PDFs in order.
func (c Client) Merge(ctx context.Context, call provider.Call, inputs []string, to Target) (Written, error) {
	return c.rewrite(ctx, call, inputs, to, allPages, func(stage string) []string {
		args := []string{"merge", "-o", stage}
		for _, path := range inputs {
			args = append(args, fileArg(path))
		}
		return args
	})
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
	})
}

// Poster splits each page into tiles.
func (c Client) Poster(ctx context.Context, call provider.Call, input string, to Target, columns, rows int, margin string) (Written, error) {
	tiles := func(_ session, docs []Document) (int, error) { return docs[0].Pages * columns * rows, nil }
	return c.rewrite(ctx, call, []string{input}, to, tiles, func(stage string) []string {
		return []string{"poster", "-x", strconv.Itoa(columns), "-y", strconv.Itoa(rows), "-m", margin, fileArg(input), stage}
	})
}

// Recolor changes the color space of a PDF.
func (c Client) Recolor(ctx context.Context, call provider.Call, input string, to Target, space string) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, allPages, func(stage string) []string {
		return []string{"recolor", "-c", space, "-o", stage, fileArg(input)}
	})
}

// Trim removes the content outside a page box, or inside it.
func (c Client) Trim(ctx context.Context, call provider.Call, input string, to Target, box, margin string, exclude bool) (Written, error) {
	return c.rewrite(ctx, call, []string{input}, to, allPages, func(stage string) []string {
		args := []string{"trim", "-b", box, "-m", margin}
		if exclude {
			args = append(args, "-e")
		}
		return append(args, "-o", stage, fileArg(input))
	})
}

// Create makes a PDF with one page per content file.
func (c Client) Create(ctx context.Context, call provider.Call, pages []string, to Target) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: pages, format: "pdf", verify: pdf.Verify,
		plan: func(session, []Document) (int, error) { return len(pages), nil },
		make: func(s session, _ []Document, stage string, w *Written) error {
			args := []string{"create", "-o", stage}
			for _, path := range pages {
				args = append(args, fileArg(path))
			}
			_, err := s.run(pages[0], args...)
			if err == nil {
				return s.reopen(stage, w)
			}
			// The error names no page file, so each one runs alone until one fails.
			for _, path := range pages {
				if _, alone := s.run(path, "create", "-o", stage, fileArg(path)); alone != nil {
					return alone
				}
			}
			return err
		},
	})
}
