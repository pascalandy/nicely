package client

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/pascalandy/nicely/sdk/platform"
)

func (c *Client) ExportAttachment(path string) error {
	_, err := c.run(c.password, "attachment-export", "--", platform.FileArg(c.args[0]), c.args[1], c.args[2], path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return broken
	}
	if info.Size() == 0 {
		return Failure{Empty}
	}
	c.Stats.Attachments = 1
	return nil
}
func (c *Client) ExportXML(path string) error  { return c.export(path, "xml") }
func (c *Client) ExportCSV(path string) error  { return c.export(path, "csv") }
func (c *Client) ExportHTML(path string) error { return c.export(path, "html") }

func (c *Client) export(path, format string) error {
	db := platform.FileArg(c.args[0])
	b, err := c.run(c.password, "export", "-f", format, "--", db)
	if err != nil {
		return err
	}
	if format == "xml" {
		t, err := decodeTree(b, true)
		if errors.Is(err, invalid) {
			return broken
		}
		if err != nil {
			return err
		}
		info, err := c.InfoCount(db)
		if err != nil {
			return err
		}
		if info != len(t.titles(true)) {
			return broken
		}
		c.Stats = t.Stats
	} else {
		t, err := c.snapshot(db, c.password)
		if err != nil {
			return err
		}
		names := t.titles(format == "html")
		if !validTable(format, b, names) {
			return broken
		}
		c.Stats.Entries = len(names)
	}
	return os.WriteFile(path, b, 0o600)
}

func (c *Client) InfoCount(path string) (int, error) {
	b, err := c.run(c.password, "db-info", "--", path)
	if err != nil {
		return 0, err
	}
	r, err := parse("db-info", string(b))
	return r.Count, err
}

func (t *tree) titles(active bool) []string {
	var names []string
	for id, n := range t.Nodes {
		if n.Group || active && t.inside(id, t.Bin) {
			continue
		}
		title := t.Places[id].Title
		names = append(names, title)
	}
	slices.Sort(names)
	return names
}

func validTable(format string, b []byte, want []string) bool {
	var got []string
	if format == "csv" {
		rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
		if err != nil || len(rows) == 0 || len(rows[0]) != 10 || rows[0][0] != "Group" || rows[0][1] != "Title" || !bytes.HasSuffix(b, []byte("\n")) {
			return false
		}
		for _, row := range rows[1:] {
			got = append(got, row[1])
		}
	} else {
		var ok bool
		got, ok = htmlTitles(b)
		if !ok {
			return false
		}
	}
	slices.Sort(got)
	return slices.Equal(got, want)
}

// KeePassXC emits HTML with unclosed void elements. Validate the nesting of all other tags.
func htmlTitles(b []byte) ([]string, bool) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	var stack, names []string
	var body, closed, table bool
	for {
		token, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false
		}
		switch v := token.(type) {
		case xml.StartElement:
			tag := v.Name.Local
			if closed || len(stack) == 0 && tag != "html" {
				return nil, false
			}
			if slices.Contains(xml.HTMLAutoClose, tag) {
				continue
			}
			if tag == "body" {
				body = true
			}
			if tag == "table" && slices.Contains(stack, "body") {
				table = true
			}
			if tag == "caption" {
				if !slices.Contains(stack, "table") {
					return nil, false
				}
				names = append(names, "")
			}
			stack = append(stack, tag)
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1] != v.Name.Local {
				return nil, false
			}
			stack = stack[:len(stack)-1]
			closed = len(stack) == 0
		case xml.CharData:
			if len(stack) == 0 && len(bytes.TrimSpace(v)) != 0 {
				return nil, false
			}
			if slices.Contains(stack, "caption") {
				names[len(names)-1] += string(v)
			}
		}
	}
	return names, body && closed && table
}
