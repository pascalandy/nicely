package pdfcpu

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/pdfcpu/client"
)

// reads holds the commands that only read one PDF.
var reads = map[string]handler{
	"info":                info,
	"validate":            validate,
	"boxes list":          boxes,
	"images list":         images,
	"attachments list":    attachments,
	"portfolio list":      attachments,
	"bookmarks list":      bookmarks,
	"annotations list":    annotations,
	"keywords list":       keywords,
	"properties list":     properties,
	"form list":           fieldsOfForm,
	"pagelayout list":     setting("pagelayout"),
	"pagemode list":       setting("pagemode"),
	"viewerpref list":     preferences,
	"permissions list":    permissions,
	"signatures validate": signatures,
}

func info(r request) (answer, error) {
	auth, err := client.Password(r.Flags["password-file"])
	if err != nil {
		return answer{}, err
	}
	d, err := r.client.Open(r.Args[0], auth...)
	if err != nil {
		return answer{}, err
	}
	i := d.Info
	data := fields{
		"input": r.Args[0], "version": i.Version, "pages": i.Pages, "page_sizes": i.Sizes, "size_count": len(i.Sizes),
		"title": i.Title, "author": i.Author, "subject": i.Subject, "producer": i.Producer, "creator": i.Creator,
		"created": i.Created, "modified": i.Modified, "tagged": i.Tagged, "linearized": i.Linearized,
		"watermarked": i.Watermarked, "form": i.Form, "signatures": i.Signatures, "bookmarks": i.Bookmarks,
		"encrypted": i.Encrypted, "attachment_count": len(i.Attachments), "keyword_count": len(i.Keywords),
		"property_count": len(i.Properties), "source_repaired": d.Repaired,
	}
	sizes := make([]string, 0, len(i.Sizes))
	for _, s := range i.Sizes {
		sizes = append(sizes, fmt.Sprintf("%g x %g", s.Width, s.Height))
	}
	words := fields{"Input": show(r.Args[0]), "Pages": i.Pages, "Version": i.Version, "Sizes": strings.Join(sizes, ", "), "Title": show(i.Title), "Encrypted": i.Encrypted}
	return answer{data, "info", words}, nil
}

func validate(r request) (answer, error) {
	d, err := r.client.Validate(r.Args[0], r.on("strict"))
	if err != nil {
		return answer{}, err
	}
	data := fields{"input": r.Args[0], "valid": true, "strict": r.on("strict"), "pages": d.Info.Pages, "source_repaired": d.Repaired}
	return answer{data, "valid", fields{"Input": show(r.Args[0]), "Pages": d.Info.Pages}}, nil
}

func boxes(r request) (answer, error) {
	pages, err := r.client.Boxes(r.Args[0])
	if err != nil {
		return answer{}, err
	}
	own, rotated, lines := 0, 0, []string{}
	for _, p := range pages {
		if p.Rotation != 0 {
			rotated++
		}
		for _, b := range p.Boxes {
			if !b.Default {
				own++
				lines = append(lines, fmt.Sprintf("%d %s %g %g %g %g", p.Page, b.Name, b.Corners[0], b.Corners[1], b.Corners[2], b.Corners[3]))
			}
		}
	}
	return r.items(own, lines, fields{"pages": pages, "page_count": len(pages), "box_count": own, "rotated_count": rotated}), nil
}

func images(r request) (answer, error) {
	all, err := r.client.Images(r.Args[0])
	lines := make([]string, 0, len(all))
	for _, i := range all {
		lines = append(lines, fmt.Sprintf("%d %d %s %dx%d", i.Page, i.Object, show(i.ID), i.Width, i.Height))
	}
	return r.items(len(all), lines, fields{"images": all, "image_count": client.CountImages(all), "place_count": len(all)}), err
}

func attachments(r request) (answer, error) {
	all, err := r.client.Attachments(r.Args[0])
	files, lines := []fields{}, []string{}
	for _, a := range all {
		files = append(files, fields{"name": a.Name, "description": a.Description})
		lines = append(lines, show(a.Name))
	}
	return r.items(len(all), lines, fields{"files": files, "file_count": len(all)}), err
}

func bookmarks(r request) (answer, error) {
	all, err := r.client.Bookmarks(r.Args[0])
	lines := []string{}
	var walk func(some []client.Bookmark, depth int)
	walk = func(some []client.Bookmark, depth int) {
		for _, b := range some {
			lines = append(lines, fmt.Sprintf("%s%d %s", strings.Repeat("  ", depth), b.Page, show(b.Title)))
			walk(b.Kids, depth+1)
		}
	}
	walk(all, 0)
	return r.items(len(lines), lines, fields{"bookmarks": all, "bookmark_count": len(lines), "top_count": len(all)}), err
}

func annotations(r request) (answer, error) {
	all, err := r.client.Annotations(r.Args[0])
	lines := make([]string, 0, len(all))
	for _, a := range all {
		lines = append(lines, fmt.Sprintf("%d %d %s", a.Page, a.Object, show(a.Type)))
	}
	return r.items(len(all), lines, fields{"annotations": all, "annotation_count": len(all)}), err
}

func keywords(r request) (answer, error) {
	all, err := r.client.Keywords(r.Args[0])
	words, lines := append([]string{}, all...), []string{}
	for _, word := range all {
		lines = append(lines, show(word))
	}
	return r.items(len(all), lines, fields{"keywords": words, "keyword_count": len(all)}), err
}

func properties(r request) (answer, error) {
	all, err := r.client.Properties(r.Args[0])
	data, lines := fields{}, []string{}
	for name, value := range all {
		data[name] = value
		lines = append(lines, show(name)+" = "+show(value))
	}
	return r.items(len(all), sorted(lines), fields{"properties": data, "property_count": len(all)}), err
}

func fieldsOfForm(r request) (answer, error) {
	all, err := r.client.Form(r.Args[0])
	list, lines, locked, filled := []fields{}, []string{}, 0, 0
	for _, f := range all {
		value := f.Value
		if value == nil && f.Values != nil {
			value = f.Values
		}
		list = append(list, fields{"kind": f.Kind, "id": f.ID, "name": f.Name, "label": f.Label, "value": value, "locked": f.Locked})
		lines = append(lines, fmt.Sprintf("%s %s %s", f.ID, f.Kind, show(f.Name)))
		if f.Locked {
			locked++
		}
		if f.Filled() {
			filled++
		}
	}
	return r.items(len(all), lines, fields{"fields": list, "field_count": len(all), "locked_count": locked, "filled_count": filled}), err
}

func setting(command string) handler {
	return func(r request) (answer, error) {
		value, err := r.client.Setting(r.Args[0], command)
		lines := []string{}
		if value != "" {
			lines = append(lines, value)
		}
		return r.items(len(lines), lines, fields{"value": value, "set": value != ""}), err
	}
}

func preferences(r request) (answer, error) {
	all, err := r.client.Preferences(r.Args[0], r.on("all"))
	lines := []string{}
	for name, value := range all {
		lines = append(lines, fmt.Sprintf("%s = %v", name, value))
	}
	return r.items(len(all), sorted(lines), fields{"preferences": all, "preference_count": len(all)}), err
}

// allowed gives a name to each permission bit of the PDF standard.
var allowed = []struct {
	name string
	bit  int
}{{"print", 3}, {"modify", 4}, {"copy", 5}, {"annotate", 6}, {"fill_forms", 9}, {"extract_for_access", 10}, {"assemble", 11}, {"print_high_quality", 12}}

func permissions(r request) (answer, error) {
	p, err := r.client.Permissions(r.Args[0], r.Flags["password-file"])
	data, lines := fields{"encrypted": p.Encrypted, "permission_bits": p.Bits}, []string{}
	for _, a := range allowed {
		data[a.name] = p.Allows(a.bit)
		if p.Allows(a.bit) {
			lines = append(lines, a.name)
		}
	}
	return r.items(len(lines), lines, data), err
}

func signatures(r request) (answer, error) {
	all, err := r.client.Signatures(r.Args[0])
	lines := make([]string, 0, len(all))
	for _, s := range all {
		lines = append(lines, show(s.Kind)+": "+show(s.Status))
	}
	return r.items(len(all), lines, fields{"signatures": all, "signature_count": len(all), "intact": err == nil}), err
}
