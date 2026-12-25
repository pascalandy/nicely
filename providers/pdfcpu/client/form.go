package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Field is one form field. Kind is the name that pdfcpu gives to its group, such as textfield.
type Field struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Label   string `json:"altname"`
	Value   any    `json:"value"`
	Values  []any  `json:"values"`
	Default any    `json:"default"`
	Locked  bool   `json:"locked"`
}

// Filled reports whether the field holds a value.
func (f Field) Filled() bool {
	switch v := f.Value.(type) {
	case string:
		return v != ""
	case bool:
		return v
	}
	return f.Value != nil || len(f.Values) > 0
}

// form is one form of a form export: the fields by kind.
type form map[string]json.RawMessage

type formFile struct {
	Forms []form `json:"forms"`
}

func (f form) fields() ([]Field, error) {
	all := []Field{}
	for kind, raw := range f {
		var some []Field
		if err := json.Unmarshal(raw, &some); err != nil {
			return nil, err
		}
		for _, one := range some {
			one.Kind = kind
			all = append(all, one)
		}
	}
	slices.SortStableFunc(all, func(a, b Field) int { return strings.Compare(a.Kind+a.ID, b.Kind+b.ID) })
	return all, nil
}

// fields reads the form of a PDF, and refuses a PDF without one.
func (c *Client) fields(d Doc) ([]Field, error) {
	r, err := c.must(d.Path, line([]string{"form", "list", "--json"}, d.auth, d.link)...)
	if err != nil {
		return nil, err
	}
	var file formFile
	if err := json.Unmarshal(r.stdout, &file); err != nil || len(file.Forms) != 1 {
		return nil, broken("pdfcpu form list")
	}
	all, err := file.Forms[0].fields()
	if err != nil || len(all) == 0 {
		return nil, broken("pdfcpu form list")
	}
	return all, nil
}

// Form lists the fields of a form.
func (c *Client) Form(path string) ([]Field, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.fields(d)
}

// ExportForm writes the form as JSON, which FillForm reads.
func (c *Client) ExportForm(e Edit) (Written, error) {
	var file formFile
	w, err := c.export(e.Target, e.Source, "form", &file)
	if err != nil {
		return w, err
	}
	for _, f := range file.Forms {
		some, err := f.fields()
		if err != nil {
			return w, broken("exported form")
		}
		w.Facts["field_count"] = len(some)
	}
	return w, nil
}

func find(fields []Field, id string) (Field, bool) {
	i := slices.IndexFunc(fields, func(f Field) bool { return id != "" && (f.ID == id || f.Name == id) })
	if i < 0 {
		return Field{}, false
	}
	return fields[i], true
}

// ChangeForm locks, unlocks, resets, or removes the named fields, or every field without a name.
func (c *Client) ChangeForm(e Edit, verb string, names []string) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	before, err := c.fields(d)
	if err != nil {
		return Written{}, err
	}
	for _, name := range names {
		if _, found := find(before, name); !found {
			return Written{}, fail(CodeItemNotFound, name)
		}
	}
	return c.editDoc(e.Target, d, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"form", verb}, nil, append([]string{d.link, out}, names...)...), nil
	}, func(w *Written) error {
		after, err := c.fields(w.Doc)
		var own *Error
		if verb == "remove" && errors.As(err, &own) && own.Code == CodeNothingFound {
			after, err = nil, nil // The last field took the form with it.
		}
		if err != nil {
			return err
		}
		for _, old := range before {
			if len(names) > 0 && !slices.Contains(names, old.ID) && !slices.Contains(names, old.Name) {
				continue
			}
			now, found := find(after, old.ID)
			if verb == "remove" && found || verb != "remove" && !found || verb == "lock" && !now.Locked || verb == "unlock" && now.Locked {
				return broken("form of the new PDF")
			}
		}
		w.form(after)
		n := 0
		for _, f := range before {
			if f.Filled() {
				n++
			}
		}
		w.Facts["filled_before"] = n
		return samePages(w)
	})
}

func (w *Written) form(fields []Field) {
	locked, filled := 0, 0
	for _, f := range fields {
		if f.Locked {
			locked++
		}
		if f.Filled() {
			filled++
		}
	}
	w.Facts["field_count"], w.Facts["locked_count"], w.Facts["filled_count"] = len(fields), locked, filled
}

// known refuses data for a field that the form does not have. pdfcpu ignores such a field without a word.
func known(have, want []Field) error {
	for _, f := range want {
		id := f.ID
		if id == "" {
			id = f.Name
		}
		_, byID := find(have, f.ID)
		_, byName := find(have, f.Name)
		if !byID && !byName {
			return fail(CodeItemNotFound, id)
		}
	}
	return nil
}

// FillForm writes the values of a JSON file into a form, then compares each value.
func (c *Client) FillForm(e Edit, data string) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	have, err := c.fields(d)
	if err != nil {
		return Written{}, err
	}
	records, err := jsonRecords(data)
	if err != nil {
		return Written{}, err
	}
	if len(records) != 1 {
		return Written{}, fail(CodeInvalidData, data)
	}
	if err := known(have, records[0]); err != nil {
		return Written{}, err
	}
	link, err := c.stage(data, ".json")
	if err != nil {
		return Written{}, err
	}
	return c.newPDF(e.Target, []string{e.Source, data}, nil, func(out string) error {
		_, err := c.must(data, line([]string{"form", "fill"}, nil, d.link, link, out)...)
		return err
	}, func(w *Written) error {
		w.Before = d
		after, err := c.fields(w.Doc)
		if err != nil {
			return err
		}
		for _, want := range records[0] {
			got, found := find(after, want.ID)
			if !found {
				got, _ = find(after, want.Name)
			}
			if want.Value != nil && fmt.Sprint(got.Value) != fmt.Sprint(want.Value) || want.Values != nil && fmt.Sprint(got.Values) != fmt.Sprint(want.Values) {
				return fail(CodeInvalidData, data)
			}
		}
		w.form(after)
		return samePages(w)
	})
}

func jsonRecords(path string) ([][]Field, error) {
	var file formFile
	if err := readJSON(path, &file); err != nil {
		return nil, err
	}
	records := [][]Field{}
	for _, f := range file.Forms {
		some, err := f.fields()
		if err != nil || len(some) == 0 {
			return nil, fail(CodeInvalidData, path)
		}
		records = append(records, some)
	}
	if len(records) == 0 {
		return nil, fail(CodeInvalidData, path)
	}
	return records, nil
}
