package client

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// reading opens the program and the input of a command that writes nothing.
func (c Client) reading(ctx context.Context, call provider.Call, input string, pdf bool) (session, Document, error) {
	s, err := c.open(ctx, call)
	if err != nil {
		return s, Document{}, err
	}
	if pdf {
		d, err := s.readPDF(input)
		return s, d, err
	}
	d, err := s.readDocument(input)
	return s, d, err
}

func drifted(what string) error {
	return &RuntimeError{fmt.Errorf("unexpected output of mutool %s", what)}
}

// Resource is one font, image, or other resource of a page. Object is its number in the file.
type Resource struct {
	Kind   string `json:"kind"`
	Page   int    `json:"page"`
	Object int    `json:"object"`
	Detail string `json:"detail"`
}

var (
	resourceHead = regexp.MustCompile(`^(Mediaboxes|Fonts|Images|Shading patterns|Patterns|Form xobjects|Postscript xobjects) \((\d+)\):$`)
	resourceRow  = regexp.MustCompile(`^\t(\d+)\t\(\d+ \d+ R\):\t(.*) \((\d+) \d+ R\)$`)
	resourceKind = map[string]string{
		"Fonts": "font", "Images": "image", "Shading patterns": "shading", "Patterns": "pattern",
		"Form xobjects": "form", "Postscript xobjects": "postscript",
	}
)

// ListResources reads the resources of a PDF from the text of mutool info.
func (c Client) ListResources(ctx context.Context, call provider.Call, input, pages string) ([]Resource, error) {
	s, d, err := c.reading(ctx, call, input, true)
	if err != nil {
		return nil, err
	}
	if _, err := countPages(pages, d); err != nil {
		return nil, err
	}
	ended, err := s.run(input, append([]string{"info", fileArg(input)}, pageArgs(risingPages(pages))...)...)
	if err != nil {
		return nil, err
	}
	return parseResources(string(ended.Stdout))
}

func parseResources(text string) ([]Resource, error) {
	list, kind, left, heads := []Resource{}, "", 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		if head := resourceHead.FindStringSubmatch(line); head != nil && left == 0 {
			heads++
			kind = resourceKind[head[1]]
			left, _ = strconv.Atoi(head[2])
			continue
		}
		if left == 0 {
			continue
		}
		left--
		if kind == "" {
			continue // A media box, which list-pages reports.
		}
		row := resourceRow.FindStringSubmatch(line)
		if row == nil {
			return nil, drifted("info")
		}
		page, _ := strconv.Atoi(row[1])
		object, _ := strconv.Atoi(row[3])
		list = append(list, Resource{kind, page, object, row[2]})
	}
	if heads == 0 && !strings.Contains(text, "\nPages: ") || left != 0 {
		return nil, drifted("info")
	}
	return list, nil
}

// Match is one match of a search with its page.
type Match struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}

// Search finds a pattern in the text of a document. mutool exits 1 both without a match and on an error.
func (c Client) Search(ctx context.Context, call provider.Call, pattern, input string, fixed, ignoreCase bool) ([]Match, error) {
	if pattern == "" || strings.HasPrefix(pattern, "-") {
		return nil, &UsageError{"pattern", "the pattern must hold text and start with another character than -"}
	}
	s, _, err := c.reading(ctx, call, input, false)
	if err != nil {
		return nil, err
	}
	args := []string{"grep", "-n"}
	if fixed {
		args = append(args, "-F")
	}
	if ignoreCase {
		args = append(args, "-i")
	}
	ended, err := s.exec(input, append(args, pattern, fileArg(input))...)
	if err != nil {
		return nil, err
	}
	if err := s.diagnose(input, string(ended.Stderr)); err != nil {
		return nil, err
	}
	// A warning can stand beside the empty answer of a search without a match.
	if ended.Exit == 1 && len(ended.Stdout) == 0 && !failure.Match(ended.Stderr) {
		return []Match{}, nil
	}
	if err := s.judge(input, ended); err != nil {
		return nil, err
	}
	list := []Match{}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(ended.Stdout), "\n"), "\n") {
		number, text, ok := strings.Cut(line, "\t")
		page, err := strconv.Atoi(number)
		if !ok || err != nil {
			return nil, drifted("grep")
		}
		list = append(list, Match{page, text})
	}
	return list, nil
}

// failure finds an error in stderr. Each error of mutool has a class before error:, and a warning has none.
var failure = regexp.MustCompile(`error: |^cannot `)

var objectPath = regexp.MustCompile(`^(trailer|pages/[1-9][0-9]*|[1-9][0-9]*|[A-Z][A-Za-z0-9]*)([./][A-Za-z0-9_*+-]+)*$`)

// object reads one object. mutool prints null for an object that does not exist.
func (s session) object(input, path string, options ...string) (string, error) {
	if !objectPath.MatchString(path) {
		return "", &UsageError{"object", "invalid object path: " + path}
	}
	ended, err := s.run(input, append(append([]string{"show"}, options...), fileArg(input), path)...)
	var own *Error
	if errors.As(err, &own) && own.Code == CodeObjectNotFound {
		return "", &Error{CodeObjectNotFound, path}
	}
	if err != nil {
		return "", err
	}
	text := string(ended.Stdout)
	if value := strings.TrimSpace(text); value == "" || value == "null" || strings.HasSuffix(value, "obj\nnull\nendobj") || strings.HasSuffix(value, "obj null") {
		return "", &Error{CodeObjectNotFound, path}
	}
	return text, nil
}

// ShowObject reads one object of a PDF as text.
func (c Client) ShowObject(ctx context.Context, call provider.Call, input, path string) (string, error) {
	s, _, err := c.reading(ctx, call, input, true)
	if err != nil {
		return "", err
	}
	return s.object(input, path)
}

// parts names the mutool keyword of each part of ShowPart.
var parts = map[string]string{
	"outline": "outline", "form": "form", "javascript": "js", "page-objects": "pages", "xref": "xref", "objects": "grep",
}

// ShowPart reads one list of a PDF as text. A document without that part gives an empty text.
func (c Client) ShowPart(ctx context.Context, call provider.Call, input, part string) (string, error) {
	s, _, err := c.reading(ctx, call, input, true)
	if err != nil {
		return "", err
	}
	ended, err := s.run(input, "show", fileArg(input), parts[part])
	if err != nil {
		return "", err
	}
	text := strings.TrimRight(string(ended.Stdout), "\n")
	if strings.HasPrefix(text, "% Root/AcroForm/Fields is missing!") {
		return "", nil
	}
	return text, nil
}

// Layer is one layer and its state when a viewer opens the file.
type Layer struct {
	Number  int    `json:"number"`
	Visible bool   `json:"visible"`
	Name    string `json:"name"`
}

var layerRow = regexp.MustCompile(`^layer (\d+) \((on|off)\): (.*)$`)

// ListLayers reads the layers of a PDF. mutool prints them on stderr.
func (c Client) ListLayers(ctx context.Context, call provider.Call, input string) ([]Layer, error) {
	s, _, err := c.reading(ctx, call, input, true)
	if err != nil {
		return nil, err
	}
	ended, err := s.run(input, "draw", "-a", "-Y", fileArg(input), "1")
	if err != nil {
		return nil, err
	}
	list := []Layer{}
	for line := range strings.SplitSeq(string(ended.Stderr), "\n") {
		if row := layerRow.FindStringSubmatch(line); row != nil {
			number, _ := strconv.Atoi(row[1])
			list = append(list, Layer{number, row[2] == "on", row[3]})
		} else if strings.HasPrefix(line, "layer ") {
			return nil, drifted("draw -Y")
		}
	}
	return list, nil
}

// Fingerprint tells whether a page has color, with the MD5 of its render at 72 dots per inch.
type Fingerprint struct {
	Page  int    `json:"page"`
	Color bool   `json:"color"`
	MD5   string `json:"md5"`
}

var fingerprintRow = regexp.MustCompile(`(?m)^page .* (\d+) (color|grayscale) ([0-9a-f]{32})$`)

// FingerprintPages renders each page in memory and reads its checksum from stderr.
func (c Client) FingerprintPages(ctx context.Context, call provider.Call, input, pages string) ([]Fingerprint, error) {
	s, d, err := c.reading(ctx, call, input, false)
	if err != nil {
		return nil, err
	}
	want, err := countPages(pages, d)
	if err != nil {
		return nil, err
	}
	ended, err := s.run(input, append([]string{"draw", "-a", "-s", "f5", fileArg(input)}, pageArgs(pages)...)...)
	if err != nil {
		return nil, err
	}
	list := []Fingerprint{}
	for _, row := range fingerprintRow.FindAllStringSubmatch(string(ended.Stderr), -1) {
		page, _ := strconv.Atoi(row[1])
		list = append(list, Fingerprint{page, row[2] == "color", row[3]})
	}
	if len(list) != want {
		return nil, drifted("draw -s")
	}
	return list, nil
}
