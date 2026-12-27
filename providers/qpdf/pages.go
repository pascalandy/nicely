package qpdf

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
)

type sourceSpec struct {
	File         string `json:"file"`
	Range        string `json:"range"`
	PasswordFile string `json:"password_file"`
}

func selectPages(r *request) execution {
	sources := r.list("source")
	specs := r.list("source-spec")
	if len(sources) == 0 && len(specs) == 0 {
		r.invalid("source", "page_sources")
	}
	if len(sources) != 0 && len(specs) != 0 {
		r.invalid("source-spec", "page_sources")
	}
	pageRange, hasRange := r.call.Flags["range"]
	if hasRange && (len(sources) != 1 || len(specs) != 0) {
		r.invalid("range", "page_source_range")
	}
	r.pageRange("range", pageRange)
	var pages []client.PageSource
	for _, path := range sources {
		pages = append(pages, r.pageSource(sourceSpec{File: path, Range: pageRange}))
	}
	for _, spec := range specs {
		var source sourceSpec
		reader := json.NewDecoder(strings.NewReader(spec))
		reader.DisallowUnknownFields()
		if !json.Valid([]byte(spec)) || reader.Decode(&source) != nil || source.File == "" {
			r.invalid("source-spec", "source_spec")
			break
		}
		pages = append(pages, r.pageSource(source))
	}
	var collate *string
	if value, given := r.call.Flags["collate"]; given {
		collate = &value
		if value != "" {
			for item := range strings.SplitSeq(value, ",") {
				if !positive(item) {
					r.invalid("collate", "collate")
				}
			}
		}
	}
	return writing(r, (*client.Client).PageSelect, client.PageSelectReq{
		Input: r.input, Empty: r.is("empty"), Output: r.output, Sources: pages, Collate: collate, Common: r.common,
	})
}

func (r *request) pageSource(source sourceSpec) client.PageSource {
	if source.File != "." || r.input == "" {
		r.needFile(source.File, "source")
	}
	r.pageRange("source-spec", source.Range)
	r.passwordFile(source.PasswordFile, "source-spec")
	return client.PageSource{
		File: source.File, Range: source.Range, PasswordFile: source.PasswordFile, UseFlagSyntax: r.is("use-flag-syntax"),
	}
}

func splitPages(r *request) execution {
	r.split = true
	size := r.number("pages-per-file", 1)
	if size < 1 {
		r.invalid("pages-per-file", "positive")
	}
	req := client.PageSplitReq{Input: r.input, Output: r.output, PagesPerFile: size, Common: r.common}
	return func(ctx context.Context, c *client.Client) (report, error) {
		req.NoOverwrite = !r.conflict && !r.is("force")
		result, err := c.PageSplit(ctx, req)
		lines := r.count("qpdf.text.split", len(result.Files))
		for _, file := range result.Files {
			lines = append(lines, display(file))
		}
		data := fields{"files": result.Files}
		return r.writeOutcome(report{data, lines, result.Warnings}, result.Progress), err
	}
}

func rotatePages(r *request) execution {
	specs := r.list("spec")
	flatten := r.is("flatten-rotation")
	if len(specs) == 0 && !flatten {
		r.invalid("spec", "rotate_or_flatten")
	}
	for _, spec := range specs {
		if err := client.ValidateRotateSpec(spec); err != nil {
			r.invalid("spec", "rotate_spec")
			break
		}
		_, pages, _ := strings.Cut(spec, ":")
		r.pageRange("spec", pages)
	}
	return writing(r, (*client.Client).PageRotate, client.PageRotateReq{
		Input: r.input, Output: r.output, Rotations: specs, FlattenRotation: flatten, Common: r.common,
	})
}

func stampPages(method writeMethod[client.OverlayReq]) prepare {
	return func(r *request) execution {
		stamp := r.flag("stamp")
		password := r.flag("stamp-password-file")
		r.needFile(stamp, "stamp")
		r.passwordFile(password, "stamp-password-file")
		from := r.rangeFlag("from")
		repeat := r.rangeFlag("repeat")
		_, fromSpecified := r.call.Flags["from"]
		if fromSpecified && from == "" && repeat == "" {
			r.invalid("from", "repeat_range")
		}
		return writing(r, method, client.OverlayReq{
			Input: r.input, Output: r.output, Stamp: stamp, StampPasswordFile: password, Common: r.common,
			From: from, FromSpecified: fromSpecified, To: r.rangeFlag("to"), Repeat: repeat,
		})
	}
}

func setLabels(r *request) execution {
	specs := r.list("spec")
	if len(specs) == 0 {
		r.invalid("spec", "labels")
	}
	for i, spec := range specs {
		page, properties, separated := strings.Cut(spec, ":")
		style, tail, hasStart := strings.Cut(properties, "/")
		start, _, _ := strings.Cut(tail, "/")
		switch {
		case !separated || !pageNumber(page) || i == 0 && page != "1":
			r.invalid("spec", "labels")
		case style != "" && (len(style) != 1 || strings.IndexByte("DAaRr", style[0]) < 0):
			r.invalid("spec", "labels")
		case hasStart && start != "" && !positive(start):
			r.invalid("spec", "labels")
		}
	}
	r.reject(client.ValidatePageLabelOrder(specs))
	return writing(r, (*client.Client).SetPageLabels, client.SetLabelsReq{
		Input: r.input, Output: r.output, Specs: specs, Common: r.common,
	})
}

func (r *request) rangeFlag(name string) string {
	value := r.flag(name)
	r.pageRange(name, value)
	return value
}

func (r *request) pageRange(field, value string) {
	if value == "" {
		return
	}
	ranges, parity, hasParity := strings.Cut(value, ":")
	if hasParity && parity != "even" && parity != "odd" {
		r.invalid(field, "page_range_syntax")
		return
	}
	first := true
	for group := range strings.SplitSeq(ranges, ",") {
		body, exclusion := strings.CutPrefix(group, "x")
		start, end, bounded := strings.Cut(body, "-")
		if first && exclusion || !pageNumber(start) || bounded && !pageNumber(end) {
			r.invalid(field, "page_range_syntax")
			return
		}
		first = false
	}
}

func pageNumber(value string) bool {
	reverse, _ := strings.CutPrefix(value, "r")
	return value == "z" || positive(reverse)
}
