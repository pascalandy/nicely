package client

import (
	"path/filepath"
	"slices"
	"strings"
)

// Rewrite holds the options of the filter mode.
type Rewrite struct{ Compress, Uncompress, Flatten, Appearances, DropXFA, DropXMP bool }

func (o Rewrite) words() []string {
	var out []string
	for _, row := range []struct {
		on   bool
		word string
	}{
		{o.Flatten, "flatten"},
		{o.Appearances, "need_appearances"},
		{o.Compress, "compress"},
		{o.Uncompress, "uncompress"},
		{o.DropXFA, "drop_xfa"},
		{o.DropXMP, "drop_xmp"},
	} {
		if row.on {
			out = append(out, row.word)
		}
	}
	return out
}

// kept reports whether the file shows each option.
func (o Rewrite) kept(f Facts) bool {
	return (!o.Uncompress || f.Compressed == 0) && (!o.DropXFA || !f.XFA) && (!o.DropXMP || !f.XMP)
}

// Rewrite copies one document through pdftk, which also repairs its cross-reference table.
func (c *Client) Rewrite(t Target, input string, o Rewrite) (Document, error) {
	if err := t.prepare(input); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	return c.document(t, before, func(stage string, d *Document) error {
		_, facts, err := c.write(stage, before.Pages, slices.Concat(inputs(input), []string{""}, o.words())...)
		if err == nil && !o.kept(facts) {
			err = broken("pdftk did not apply an option")
		}
		if err != nil {
			return err
		}
		fields, err := c.Fields(stage)
		if err == nil && o.Flatten && len(fields.Fields) > 0 {
			err = broken("the flat file still has a form")
		}
		d.Facts, d.Fields = facts, len(fields.Fields)
		return err
	})
}

// document publishes the file that produce makes.
func (c *Client) document(t Target, before Report, produce func(stage string, d *Document) error) (Document, error) {
	d := Document{Pages: len(before.Pages), Restricted: before.Restricted}
	var err error
	d.Saved, err = t.publish(pdfFormat, func(stage string) error { return produce(stage, &d) })
	return d, err
}

// Assemble joins inputs with cat or shuffle. KeepID is first, final, or empty.
func (c *Client) Assemble(t Target, operation string, paths, ranges []string, keepID string) (Document, error) {
	if err := t.prepare(paths...); err != nil {
		return Document{}, err
	}
	docs := make([]Report, len(paths))
	var all Report
	for i, path := range paths {
		var err error
		if docs[i], err = c.report(path); err != nil {
			return Document{}, err
		}
		all.Restricted = all.Restricted || docs[i].Restricted
	}
	list, err := plan(ranges, docs, operation == "shuffle")
	if err != nil {
		return Document{}, err
	}
	all.Pages = pagesOf(list, docs)
	return c.document(t, all, func(stage string, d *Document) error {
		args := slices.Concat(inputs(paths...), []string{operation}, ranges, []string{""})
		if keepID != "" {
			args = append(args, "keep_"+keepID+"_id")
		}
		got, facts, err := c.write(stage, all.Pages, args...)
		from := docs[0].IDs
		if keepID == "final" {
			from = docs[len(docs)-1].IDs
		}
		// The second ID can change with each save. The first one names the document.
		if err == nil && keepID != "" && len(from) > 0 && (len(got.IDs) == 0 || got.IDs[0] != from[0]) {
			err = broken("pdftk did not keep the ID")
		}
		d.Facts = facts
		return err
	})
}

// Rotate turns the pages of ranges, and keeps the others.
func (c *Client) Rotate(t Target, input string, ranges []string) (Document, error) {
	if err := t.prepare(input); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	want, err := rotate(ranges, before)
	if err != nil {
		return Document{}, err
	}
	return c.document(t, before, func(stage string, d *Document) error {
		_, facts, err := c.write(stage, want, slices.Concat(inputs(input), []string{"rotate"}, ranges)...)
		for i, page := range want {
			if page.Rotation != before.Pages[i].Rotation {
				d.Changed++
			}
		}
		d.Facts = facts
		return err
	})
}

// Overlay draws the pages of over on or under the pages of input. EachPage pairs them, and repeats the last one.
func (c *Client) Overlay(t Target, operation, input, over string, eachPage bool) (Document, error) {
	if err := t.prepare(input, over); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	layer, err := c.report(over)
	if err != nil {
		return Document{}, err
	}
	used := 1
	if eachPage {
		operation, used = "multi"+operation, min(len(layer.Pages), len(before.Pages))
	}
	before.Restricted = before.Restricted || layer.Restricted
	return c.document(t, before, func(stage string, d *Document) error {
		// A plain copy shows how many drawings the input has already.
		_, plain, err := c.write(stage+"-plain", before.Pages, inputs(input)...)
		if err != nil {
			return err
		}
		_, facts, err := c.write(stage, before.Pages, append(inputs(input), operation, local(over))...)
		if err == nil && facts.Forms-plain.Forms < used {
			err = broken("pdftk did not add each layer")
		}
		facts.Forms = used
		d.Facts = facts
		return err
	})
}

// Protection holds the options of an encryption. Strength is a word of pdftk without its prefix.
type Protection struct {
	Strength            string
	OwnerFile, UserFile string
	Allow               []string
	owner, user         string
}

var revisions = map[string]int{"40bit": 2, "128bit": 3, "aes128": 4}

// Encrypt writes a copy that needs a password to open or to change.
func (c *Client) Encrypt(t Target, input string, p Protection) (Document, error) {
	files := []string{input, p.OwnerFile}
	if p.UserFile != "" {
		files = append(files, p.UserFile)
	}
	if err := t.prepare(files...); err != nil {
		return Document{}, err
	}
	var err error
	if p.owner, err = readPassword(p.OwnerFile); err != nil {
		return Document{}, err
	}
	if p.UserFile != "" {
		if p.user, err = readPassword(p.UserFile); err != nil {
			return Document{}, err
		}
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	return c.document(t, before, func(stage string, d *Document) error {
		args := append(inputs(input), "output", local(stage), "encrypt_"+p.Strength)
		if len(p.Allow) > 0 {
			args = append(append(args, "allow"), p.Allow...)
		}
		args, secrets := append(args, "owner_pw", "PROMPT"), []string{p.owner}
		if p.user != "" {
			args, secrets = append(args, "user_pw", "PROMPT"), append(secrets, p.user)
		}
		r, err := c.run(secrets, append(args, "dont_ask")...)
		if err == nil {
			err = check(input, r)
		}
		if err != nil {
			return err
		}
		return c.checkEncrypted(stage, before, p, d)
	})
}

// checkEncrypted opens the file with the owner password, then without one.
func (c *Client) checkEncrypted(stage string, before Report, p Protection, d *Document) error {
	got, err := c.report(stage, p.owner)
	if err != nil || !slices.Equal(got.Pages, before.Pages) {
		return broken("the owner password does not open the file")
	}
	open, err := c.report(stage)
	if p.user == "" && (err != nil || !open.Restricted) || p.user != "" && !isCode(err, CodePasswordRequired) {
		return broken("the file is not protected as asked")
	}
	d.Facts, err = readFacts(stage)
	if err == nil && d.Revision != revisions[p.Strength] {
		err = broken("the file has another encryption")
	}
	return err
}

// Decrypt writes a copy without a password.
func (c *Client) Decrypt(t Target, input, passwordFile string) (Document, error) {
	if err := t.prepare(input, passwordFile); err != nil {
		return Document{}, err
	}
	password, err := readPassword(passwordFile)
	if err != nil {
		return Document{}, err
	}
	switch open, err := c.report(input); {
	case err == nil && !open.Restricted:
		return Document{}, usage("plain", input)
	case err != nil && !isCode(err, CodePasswordRequired):
		return Document{}, err
	}
	before, err := c.report(input, password)
	if err != nil {
		return Document{}, err
	}
	return c.document(t, before, func(stage string, d *Document) error {
		r, err := c.run([]string{password}, append(inputs(input), "input_pw", "PROMPT", "output", local(stage), "dont_ask")...)
		if err == nil {
			err = check(input, r)
		}
		if err != nil {
			return err
		}
		got, err := c.report(stage)
		if err != nil || got.Restricted || !slices.Equal(got.Pages, before.Pages) {
			return broken("the copy is not a plain copy")
		}
		d.Facts, err = readFacts(stage)
		return err
	})
}

// fontFile reports a font that is a file, not the name of a family.
func fontFile(font string) bool {
	return strings.Contains(font, "/") || filepath.Ext(font) != ""
}
