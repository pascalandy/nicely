package client

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Document is what a PDF file of weasyprint holds.
type Document struct {
	Pages, Attachments, Fields int
	Tagged, Language           bool
	version, declares          string
	// sums holds the MD5 sum of each attachment, and dropped counts the ones that a variant left out.
	sums    []string
	dropped int
}

var (
	errPDF = errors.New("malformed PDF file")
	// errButton reports the reference that weasyprint writes for a button that it did not add to the file.
	errButton = errors.New("the PDF file names a missing button")
)

var (
	catalogPages = regexp.MustCompile(`^<</Type /Catalog/Pages ([0-9]+) 0 R`)
	pageTree     = regexp.MustCompile(`^<</Type /Pages/Kids \[([0-9R ]+)\]/Count ([0-9]+)>>$`)
	pageStart    = regexp.MustCompile(`^<</Type /Page/.*?/MediaBox \[[-0-9.]+ [-0-9.]+ [-0-9.]+ [-0-9.]+\]/Contents ([0-9]+) 0 R`)
	structure    = regexp.MustCompile(`/StructTreeRoot ([0-9]+) 0 R`)
	metadata     = regexp.MustCompile(`/Metadata ([0-9]+) 0 R`)
	language     = regexp.MustCompile(`/Lang (?:\(x\)|<[0-9a-f]+>)`)
	formFields   = regexp.MustCompile(`/AcroForm <</Fields \[([0-9R ]*)\]`)
	embedded     = regexp.MustCompile(`/EF <</F ([0-9]+) 0 R>>`)
	reference    = regexp.MustCompile(`([0-9]+) 0 R`)
)

// readDocument reads every object of the file, then the parts that a result names.
// sdk/pdf refuses these files, because weasyprint keeps the catalog in an object stream.
func readDocument(raw []byte) (Document, error) {
	f, err := parseFile(raw)
	if err != nil {
		return Document{}, err
	}
	if err := f.checkReferences(); err != nil {
		return Document{}, err
	}
	d := Document{version: f.version}
	root := f.objects[f.root].text
	if err := d.countPages(f, root); err != nil {
		return d, err
	}
	if tree := structure.FindStringSubmatch(root); tree != nil && strings.Contains(root, "/MarkInfo <</Marked true>>") {
		d.Tagged = strings.HasPrefix(f.objects[number(tree[1])].text, "<</Type /StructTreeRoot")
	}
	d.Language = language.MatchString(root)
	if form := formFields.FindStringSubmatch(root); form != nil {
		for _, ref := range reference.FindAllStringSubmatch(form[1], -1) {
			// weasyprint lists the buttons of a radio group next to the group.
			if !strings.Contains(f.objects[number(ref[1])].text, "/Parent ") {
				d.Fields++
			}
		}
	}
	if meta := metadata.FindStringSubmatch(root); meta != nil {
		content, err := f.objects[number(meta[1])].content()
		if err != nil {
			return d, err
		}
		if d.declares, err = readMetadata(content); err != nil {
			return d, err
		}
	}
	return d, d.readAttachments(f)
}

func (d *Document) countPages(f pdfFile, root string) error {
	top := catalogPages.FindStringSubmatch(root)
	if top == nil {
		return errPDF
	}
	tree := pageTree.FindStringSubmatch(f.objects[number(top[1])].text)
	if tree == nil {
		return errPDF
	}
	for _, ref := range reference.FindAllStringSubmatch(tree[1], -1) {
		page := pageStart.FindStringSubmatch(f.objects[number(ref[1])].text)
		if page == nil || f.objects[number(page[1])].data == nil {
			return errPDF
		}
		d.Pages++
	}
	if d.Pages == 0 || d.Pages != number(tree[2]) {
		return errPDF
	}
	return nil
}

func (d *Document) readAttachments(f pdfFile) error {
	for _, o := range f.objects {
		if !strings.HasPrefix(o.text, "<</Type /Filespec") {
			continue
		}
		file := embedded.FindStringSubmatch(o.text)
		if file == nil {
			d.dropped++
			continue
		}
		content, err := f.objects[number(file[1])].content()
		if err != nil {
			return err
		}
		hash, err := sum(bytes.NewReader(content))
		if err != nil {
			return err
		}
		d.sums = append(d.sums, hash)
	}
	d.Attachments = len(d.sums)
	return nil
}

// checkReferences looks for each object that another object names.
func (f pdfFile) checkReferences() error {
	for _, o := range f.objects {
		if strings.Contains(o.text, "None 0 R") {
			return errButton
		}
		for _, ref := range reference.FindAllStringSubmatch(o.text, -1) {
			if _, found := f.objects[number(ref[1])]; !found {
				return errPDF
			}
		}
	}
	return nil
}

// number reads digits that a pattern already checked. Digits beyond an int give a number that no object has.
func number(text string) int {
	n, err := strconv.Atoi(text)
	if err != nil {
		return -1
	}
	return n
}
