package client

import (
	"bytes"
	"os"
	"slices"
)

// Form is the field list of a document.
type Form struct {
	Fields     []Field
	Pages      int
	Restricted bool
}

func (c *Client) text(path, operation string) (result, error) {
	r, err := c.run(nil, append(inputs(path), operation)...)
	if err == nil {
		err = check(path, r)
	}
	return r, err
}

// Info reads the metadata, the bookmarks, and the pages of a document.
func (c *Client) Info(path string) (Report, error) {
	if err := checkInputs(path); err != nil {
		return Report{}, err
	}
	return c.report(path)
}

// Fields reads the form of a document. A document without a form gives an empty list.
func (c *Client) Fields(path string) (Form, error) {
	if err := checkInputs(path); err != nil {
		return Form{}, err
	}
	r, err := c.text(path, "dump_data_fields_utf8")
	if err != nil {
		return Form{}, err
	}
	list, err := parseFields(string(r.stdout))
	return Form{Fields: list, Restricted: r.restricted()}, err
}

// Annotations reads the annotations of a document, and whether its owner password is missing.
func (c *Client) Annotations(path string) ([]Annotation, bool, error) {
	if err := checkInputs(path); err != nil {
		return nil, false, err
	}
	r, err := c.text(path, "dump_data_annots")
	if err != nil {
		return nil, false, err
	}
	list, err := parseAnnotations(string(r.stdout))
	return list, r.restricted(), err
}

// ExportInfo saves the report that UpdateInfo reads. Entities writes each character outside ASCII as an XML entity.
func (c *Client) ExportInfo(t Target, input string, entities bool) (Saved, Report, error) {
	if err := t.prepare(input); err != nil {
		return Saved{}, Report{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Saved{}, Report{}, err
	}
	operation := "dump_data_utf8"
	if entities {
		operation = "dump_data"
	}
	saved, err := t.publish(format{}, func(stage string) error {
		if err := c.produce(stage, append(inputs(input), operation)...); err != nil {
			return err
		}
		data, err := os.ReadFile(stage)
		if err != nil {
			return broken("no report")
		}
		got, err := parseReport(string(data))
		if err == nil && (!slices.Equal(got.Pages, before.Pages) || len(got.Info) != len(before.Info) || len(got.Bookmarks) != len(before.Bookmarks)) {
			err = broken("the saved report differs")
		}
		return err
	})
	return saved, before, err
}

// UpdateInfo changes the metadata of a document. pdftk skips a record that it cannot read, and exits 0,
// so each of its messages refuses the data file. A bookmark after the last page also gets no message.
func (c *Client) UpdateInfo(t Target, input, data string, entities bool) (Document, error) {
	if err := t.prepare(input, data); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	operation := "update_info_utf8"
	if entities {
		operation = "update_info"
	}
	return c.document(t, before, func(stage string, d *Document) error {
		got, facts, err := c.write(stage, nil, append(inputs(input), operation, local(data))...)
		if err != nil {
			return err
		}
		if len(got.Pages) != len(before.Pages) {
			return broken("the update changed the number of pages")
		}
		if got.lostBookmarks() > before.lostBookmarks() {
			return fail(CodeDataInvalid, data)
		}
		d.Facts, d.Changed = facts, changes(before, got)
		return nil
	})
}

// changes counts the parts that differ: Info, bookmarks, labels, pages, and IDs.
func changes(a, b Report) (n int) {
	for _, same := range []bool{
		slices.Equal(a.Info, b.Info), slices.Equal(a.Bookmarks, b.Bookmarks), slices.Equal(a.Labels, b.Labels),
		slices.Equal(a.Pages, b.Pages), slices.Equal(a.IDs, b.IDs),
	} {
		if !same {
			n++
		}
	}
	return n
}

// ExportForm saves the form values as an FDF file.
func (c *Client) ExportForm(t Target, input string) (Saved, Form, error) {
	if err := t.prepare(input); err != nil {
		return Saved{}, Form{}, err
	}
	form, err := c.Fields(input)
	if err != nil {
		return Saved{}, form, err
	}
	if len(form.Fields) == 0 {
		return Saved{}, form, fail(CodeNoForm, input)
	}
	before, err := c.report(input)
	if err != nil {
		return Saved{}, form, err
	}
	form.Pages = len(before.Pages)
	saved, err := t.publish(fdfFormat, func(stage string) error {
		if err := c.produce(stage, append(inputs(input), "generate_fdf")...); err != nil {
			return err
		}
		data, err := os.ReadFile(stage)
		if err != nil || !holds(data, form.Fields) {
			return broken("the data file lacks a field")
		}
		return nil
	})
	return saved, form, err
}

// holds reports an FDF file with its field list, a name, and a value for each field that has one.
func holds(data []byte, fields []Field) bool {
	filled := 0
	for _, f := range fields {
		if f.Value != "" {
			filled++
		}
	}
	return bytes.Contains(data, []byte("/Fields [")) && bytes.Contains(data, []byte("/T (")) && bytes.Count(data, []byte("/V ")) >= filled
}

// Fill holds the options of fill_form.
type Fill struct {
	Rewrite
	Font string
}

// FillForm puts the values of an FDF or XFDF file in a form. pdftk ignores a name that the form lacks,
// so Changed counts the fields with a new value. A first copy keeps its form, because a flat one has no field to read.
func (c *Client) FillForm(t Target, input, data string, o Fill) (Document, error) {
	paths := []string{input, data}
	font := o.Font
	if fontFile(font) {
		paths, font = append(paths, font), local(font)
	}
	if err := t.prepare(paths...); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	form, err := c.Fields(input)
	if err != nil {
		return Document{}, err
	}
	if len(form.Fields) == 0 {
		return Document{}, fail(CodeNoForm, input)
	}
	return c.document(t, before, func(stage string, d *Document) error {
		fill := append(inputs(input), "fill_form", local(data))
		if _, _, err := c.write(stage+"-form", before.Pages, fill...); err != nil {
			return err
		}
		filled, err := c.Fields(stage + "-form")
		if err != nil || len(filled.Fields) != len(form.Fields) {
			return broken("the filled form has other fields")
		}
		for i, field := range filled.Fields {
			if field.Value != form.Fields[i].Value {
				d.Changed++
			}
		}
		args := slices.Concat(fill, []string{""}, o.words())
		if font != "" {
			args = append(args, "replacement_font", font)
		}
		_, facts, err := c.write(stage, before.Pages, args...)
		if err == nil && !o.kept(facts) {
			err = broken("pdftk did not apply an option")
		}
		if err != nil {
			return err
		}
		after, err := c.Fields(stage)
		if err == nil && (o.Flatten == (len(after.Fields) > 0)) {
			err = broken("the form of the file differs from the request")
		}
		d.Facts, d.Fields = facts, len(form.Fields)
		return err
	})
}
