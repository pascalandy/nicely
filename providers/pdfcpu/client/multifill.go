package client

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// csvRecords reads the header as field names. A star before a name locks the field.
// A name with @ is a command of pdfcpu that can read an image or choose a file name, so the client refuses it.
func csvRecords(path string) ([][]Field, error) {
	if err := checkInput(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, broken(err.Error())
	}
	defer func() { _ = f.Close() }()
	reader := csv.NewReader(f)
	var records [][]Field
	var header []Field
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fail(CodeInvalidData, path)
		}
		if header != nil {
			record := slices.Clone(header)
			for i := range record {
				record[i].Value = row[i]
			}
			records = append(records, record)
			continue
		}
		for _, name := range row {
			name = strings.TrimPrefix(name, "*")
			if name == "" || name[0] == '@' {
				return nil, fail(CodeInvalidData, path)
			}
			header = append(header, Field{ID: name, Name: name})
		}
	}
	if len(records) == 0 {
		return nil, fail(CodeInvalidData, path)
	}
	return records, nil
}

// MultiFill fills a form once per record of a JSON or CSV file. Merge gives one PDF with every filled form.
func (c *Client) MultiFill(t Target, source, data string, merge bool) (Parts, error) {
	d, err := c.Open(source)
	if err != nil {
		return Parts{}, err
	}
	have, err := c.fields(d)
	if err != nil {
		return Parts{}, err
	}
	var records [][]Field
	switch strings.ToLower(filepath.Ext(data)) {
	case ".json":
		records, err = jsonRecords(data)
	case ".csv":
		records, err = csvRecords(data)
	default:
		return Parts{}, usage("records", data)
	}
	if err != nil {
		return Parts{}, err
	}
	for _, record := range records {
		if err := known(have, record); err != nil {
			return Parts{}, err
		}
	}
	link, err := c.stage(data, "")
	if err != nil {
		return Parts{}, err
	}
	mode, want := "--mode=single", len(records)
	if merge {
		mode, want = "--mode=merge", 1
	}
	name := strings.TrimSuffix(filepath.Base(d.link), filepath.Ext(d.link))
	return c.parts(t, Doc{Path: data}, func(dir string) []string {
		return line([]string{"form", "multifill", mode}, nil, d.link, link, dir)
	}, func(p *Parts, dir string) error {
		if merge && len(p.Names) == 1 {
			// pdfcpu gives the merged PDF the name of the empty form. Another name can stay beside it.
			old := p.Names[0]
			p.Names[0] = name + "_filled.pdf"
			// stagedreplace: Rename the single generated form inside the private work directory.
			if err := os.Rename(filepath.Join(dir, old), filepath.Join(dir, p.Names[0])); err != nil {
				return broken(err.Error())
			}
		}
		if err := c.countPages(p, dir); err != nil {
			return err
		}
		if len(p.Names) != want || p.Pages != len(records)*d.Info.Pages {
			return broken("filled forms")
		}
		p.Facts["record_count"] = len(records)
		if merge {
			return nil
		}
		for i, record := range records {
			path := filepath.Join(dir, fmt.Sprintf("%s_%02d.pdf", name, i+1))
			after, err := c.fields(Doc{Path: path, link: path})
			if err != nil {
				return outcomeOr(err, broken("a filled form"))
			}
			if !taken(after, record) {
				return fail(CodeInvalidData, data)
			}
		}
		return nil
	})
}

// taken reports whether each text field holds the text of the record.
// A star before a text locks the field, and a comma separates the values of a list, so those texts differ.
func taken(fields, record []Field) bool {
	for _, want := range record {
		got, found := find(fields, want.ID)
		if !found {
			got, _ = find(fields, want.Name)
		}
		text, isText := want.Value.(string)
		if got.Kind == "textfield" && isText && !strings.ContainsAny(text, "*,") && got.Value != text {
			return false
		}
	}
	return true
}
