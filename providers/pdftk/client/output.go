package client

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Target is the file of a call. A dry run makes and checks the same file in a private temporary folder.
type Target struct {
	Path          string
	DryRun, Force bool
}

// Saved describes the published file, or the plan of a dry run.
type Saved struct {
	Bytes    int64
	Replaces bool
}

// format holds the first and the last bytes of a complete file. The report of dump_data has no such marks.
type format struct{ start, end string }

var (
	pdfFormat = format{"%PDF-", "%%EOF"}
	fdfFormat = format{"%FDF-", "%%EOF"}
)

func (t Target) file() platform.FileOutput {
	return platform.FileOutput{Path: t.Path, Replace: t.Force}
}

// prepare checks every path before pdftk starts.
func (t Target) prepare(inputs ...string) error {
	if err := checkInputs(inputs...); err != nil {
		return err
	}
	for _, path := range inputs {
		if platform.CheckDistinctPaths(path, t.Path) != nil {
			return usage("same", t.Path)
		}
	}
	return outputError(t.Path, t.file().Check())
}

// publish gives produce a private file. The SDK then copies that file, and the copy must hold the bytes that produce checked.
func (t Target) publish(f format, produce func(stage string) error) (Saved, error) {
	var saved Saved
	if _, err := os.Lstat(t.Path); err == nil {
		saved.Replaces = true
	}
	var checked [sha256.Size]byte
	whole := func(stage string) error {
		if err := produce(stage); err != nil {
			return err
		}
		data, err := os.ReadFile(stage)
		if err != nil || !f.whole(data) {
			return broken("pdftk wrote an incomplete file")
		}
		checked = sha256.Sum256(data)
		return nil
	}
	if t.DryRun {
		return saved, scratch(func(dir string) error { return whole(filepath.Join(dir, "result.pdf")) })
	}
	size, err := t.file().Publish(whole, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err == nil && sha256.Sum256(data) != checked {
			err = broken("the file changed before its publication")
		}
		return err
	})
	saved.Bytes = size
	return saved, outputError(t.Path, err)
}

func (f format) whole(data []byte) bool {
	return len(data) > 0 && bytes.HasPrefix(data, []byte(f.start)) && bytes.HasSuffix(bytes.TrimRight(data, "\r\n "), []byte(f.end))
}

// scratch gives use a private folder outside the folders of the user.
func scratch(use func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-pdftk-")
	if err != nil {
		return broken("no temporary folder")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return use(dir)
}

// Facts is what the objects of a PDF show. pdftk writes each object in the clear, outside an object stream.
type Facts struct {
	// Compressed counts the streams with Flate compression, and Forms the drawings that a stamp or a background adds.
	Compressed, Forms int
	// Fonts counts the TrueType fonts inside the file.
	Fonts int
	// Attached counts the file records, with or without a name of their own.
	Attached             int
	XFA, XMP, Appearance bool
	// Revision and Permissions describe the encryption.
	Revision, Permissions int
}

var (
	streamBody   = regexp.MustCompile(`(?s)\bstream\r?\n.*?endstream`)
	objectBody   = regexp.MustCompile(`(?s)\bobj\b.*?\bendobj`)
	appearance   = regexp.MustCompile(`/NeedAppearances\s+true`)
	formObject   = regexp.MustCompile(`/Subtype\s*/Form\b`)
	embedded     = regexp.MustCompile(`/EF\b`)
	metadata     = regexp.MustCompile(`/Metadata\s+\d+\s+\d+\s+R`)
	revision     = regexp.MustCompile(`/R\s+(\d+)`)
	permissions  = regexp.MustCompile(`/P\s+(-?\d+)`)
	relationship = regexp.MustCompile(`/AFRelationship\s*/(\w+)`)
)

func readFacts(path string) (Facts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Facts{}, broken("no file of pdftk")
	}
	data = streamBody.ReplaceAll(data, []byte("stream"))
	f := Facts{
		Compressed: bytes.Count(data, []byte("/FlateDecode")), Forms: len(formObject.FindAll(data, -1)), Attached: len(embedded.FindAll(data, -1)),
		Fonts: bytes.Count(data, []byte("/FontFile2")), XFA: bytes.Contains(data, []byte("/XFA")), Appearance: appearance.Match(data),
	}
	for _, object := range objectBody.FindAll(data, -1) {
		// A document names its metadata in the catalog. Another object can have its own.
		if bytes.Contains(object, []byte("/Catalog")) && metadata.Match(object) {
			f.XMP = true
		}
		if bytes.Contains(object, []byte("/Standard")) {
			f.Revision, f.Permissions = firstNumber(revision, object), firstNumber(permissions, object)
		}
	}
	return f, nil
}

func firstNumber(re *regexp.Regexp, data []byte) int {
	m := re.FindSubmatch(data)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0
	}
	return n
}

// Document is a PDF that pdftk wrote and read again.
type Document struct {
	Saved
	Facts
	Pages      int
	Restricted bool
	// Fields and Changed count the form fields, and those with a new value.
	Fields, Changed int
}

// report reads a document. Secrets holds its password, when it has one.
func (c *Client) report(path string, secrets ...string) (Report, error) {
	args := inputs(path)
	if len(secrets) > 0 {
		args = append(args, "input_pw", "PROMPT")
	}
	r, err := c.run(secrets, append(args, "dump_data_utf8")...)
	if err != nil {
		return Report{}, err
	}
	if err := check(path, r); err != nil {
		return Report{}, err
	}
	text := string(r.stdout)
	if len(secrets) > 0 {
		// The prompt stands before the report on stdout.
		_, text, _ = strings.Cut(text, promptEnd+"\n")
	}
	out, err := parseReport(text)
	out.Restricted = r.restricted()
	return out, err
}

// write runs pdftk for a stage file, then reads that file again and compares each page with want.
func (c *Client) write(stage string, want []Page, args ...string) (Report, Facts, error) {
	if err := c.produce(stage, args...); err != nil {
		return Report{}, Facts{}, err
	}
	got, err := c.report(stage)
	if err != nil {
		return got, Facts{}, broken("pdftk cannot read its own file")
	}
	if want != nil && !slices.Equal(got.Pages, want) {
		return got, Facts{}, broken("the pages of the file differ from the request")
	}
	facts, err := readFacts(stage)
	return got, facts, err
}

// produce puts the output and the options that follow it after the operation. An empty argument marks that place.
func (c *Client) produce(stage string, args ...string) error {
	at := slices.Index(args, "")
	if at < 0 {
		at = len(args)
		args = append(args, "")
	}
	full := slices.Concat(args[:at], []string{"output", local(stage)}, args[at+1:], []string{"dont_ask"})
	r, err := c.run(nil, full...)
	if err != nil {
		return err
	}
	return check(blame(args), r)
}

// blame names the file that a message of pdftk is about: the data file of the operation, or the input.
func blame(args []string) string {
	for i, word := range args[:len(args)-1] {
		if slices.Contains([]string{"fill_form", "update_info", "update_info_utf8"}, word) {
			return strings.TrimPrefix(args[i+1], "./")
		}
	}
	_, path, _ := strings.Cut(args[0], "=")
	return strings.TrimPrefix(path, "./")
}
