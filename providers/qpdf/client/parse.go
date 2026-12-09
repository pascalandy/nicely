package client

import (
	"regexp"
	"strconv"
	"strings"
)

// The parsers of this file read the text that qpdf prints for humans, the
// gap no-machine-output. Each returns false when a line drifts from the
// shape that the intake records, so the caller answers RUNTIME.

// lines splits text into its lines without the last empty one.
func lines(stdout []byte) []string {
	text := strings.TrimRight(string(stdout), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// CheckReport is what --check prints, as the experiments on plain.pdf,
// enc.pdf, lin.pdf, and badflate.pdf show.
type CheckReport struct {
	PDFVersion string   `json:"pdf_version"`
	Encrypted  bool     `json:"encrypted"`
	Linearized bool     `json:"linearized"`
	Valid      bool     `json:"valid"`
	Problems   []string `json:"problems"`
}

// encryptedLine starts the encryption details of an encrypted file.
// checkLines are the other lines that --check prints: the path, and the
// rest of those details, as the experiment on enc.pdf shows.
var (
	encryptedLine = regexp.MustCompile(`^R = \d+$`)
	checkLines    = regexp.MustCompile(`^(checking .+|P = -?\d+|User password = .*|Supplied password is (user|owner) password|[a-z ]+: (allowed|not allowed)|(stream|string|file) encryption method: \S+)$`)
)

func parseCheck(stdout []byte, findings []string) (CheckReport, bool) {
	r := CheckReport{Problems: append([]string{}, findings...)}
	encryption, linearization := 0, 0
	text := lines(stdout)
	for i := 0; i < len(text); i++ {
		line := text[i]
		switch {
		case strings.HasPrefix(line, "PDF Version: "):
			r.PDFVersion = strings.TrimPrefix(line, "PDF Version: ")
		case line == "File is not encrypted":
			encryption++
		case encryptedLine.MatchString(line):
			r.Encrypted = true
			encryption++
		case line == "File is linearized" || line == "File is not linearized":
			r.Linearized = line == "File is linearized"
			linearization++
		case line == "No syntax or stream encoding errors found; the file may still contain":
			if i+1 == len(text) || text[i+1] != "errors that qpdf cannot detect" {
				return r, false
			}
			i++
			r.Valid = len(findings) == 0
		case !checkLines.MatchString(line):
			return r, false
		}
	}
	return r, r.PDFVersion != "" && encryption == 1 && linearization == 1
}

// Page is one page that --show-pages prints.
type Page struct {
	Number   int      `json:"number"`
	Object   string   `json:"object"`
	Contents []string `json:"contents"`
	Images   []Image  `json:"images,omitempty"`
}

// Image is one image of a page that --with-images prints.
type Image struct {
	Name   string `json:"name"`
	Object string `json:"object"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

var (
	pageLine  = regexp.MustCompile(`^page (\d+): (\d+ \d+ R)$`)
	imageLine = regexp.MustCompile(`^    (/\S+): (\d+ \d+ R), (\d+) x (\d+)$`)
	refLine   = regexp.MustCompile(`^    (\d+ \d+ R)$`)
)

func parsePages(stdout []byte) ([]Page, bool) {
	pages := []Page{}
	section := ""
	for _, line := range lines(stdout) {
		if m := pageLine.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			pages = append(pages, Page{Number: n, Object: m[2], Contents: []string{}})
			continue
		}
		if len(pages) == 0 {
			return nil, false
		}
		last := &pages[len(pages)-1]
		switch {
		case line == "  images:" || line == "  content:":
			section = strings.TrimSpace(strings.TrimSuffix(line, ":"))
		case section == "images" && imageLine.MatchString(line):
			m := imageLine.FindStringSubmatch(line)
			w, _ := strconv.Atoi(m[3])
			h, _ := strconv.Atoi(m[4])
			last.Images = append(last.Images, Image{Name: m[1], Object: m[2], Width: w, Height: h})
		case section == "content" && refLine.MatchString(line):
			last.Contents = append(last.Contents, strings.TrimSpace(line))
		default:
			return nil, false
		}
	}
	return pages, true
}

// XrefEntry is one line of --show-xref, such as 2/0: compressed; stream = 1,
// index = 0.
type XrefEntry struct {
	Object     int            `json:"object"`
	Generation int            `json:"generation"`
	Type       string         `json:"type"`
	Fields     map[string]int `json:"fields"`
}

var xrefLine = regexp.MustCompile(`^(\d+)/(\d+): ([a-z ]+?)(?:; (.*))?$`)

func parseXref(stdout []byte) ([]XrefEntry, bool) {
	entries := []XrefEntry{}
	for _, line := range lines(stdout) {
		m := xrefLine.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		obj, _ := strconv.Atoi(m[1])
		gen, _ := strconv.Atoi(m[2])
		e := XrefEntry{Object: obj, Generation: gen, Type: m[3], Fields: map[string]int{}}
		for field := range strings.SplitSeq(m[4], ", ") {
			if field == "" {
				continue
			}
			name, number, found := strings.Cut(field, " = ")
			n, err := strconv.Atoi(number)
			if !found || err != nil {
				return nil, false
			}
			e.Fields[name] = n
		}
		entries = append(entries, e)
	}
	return entries, true
}

// parseCount reads the one number that --show-npages prints.
func parseCount(stdout []byte) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(string(stdout)))
	return n, err == nil && n >= 0
}

var wroteLine = regexp.MustCompile(`^qpdf: wrote file (.+)$`)

// parseWrote returns each file of the qpdf: wrote file lines of --verbose.
func parseWrote(stdout []byte) []string {
	var files []string
	for _, line := range lines(stdout) {
		if m := wroteLine.FindStringSubmatch(line); m != nil {
			files = append(files, m[1])
		}
	}
	return files
}

var progressLine = regexp.MustCompile(`^qpdf: .+: write progress: (\d+)%$`)

// parseProgress returns each percentage that --progress prints. It reports
// false when stdout holds another line, or when the percentages do not rise
// to 100.
func parseProgress(stdout []byte) ([]int, bool) {
	var steps []int
	for _, line := range lines(stdout) {
		m := progressLine.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		n, _ := strconv.Atoi(m[1])
		if n > 100 || (len(steps) > 0 && n < steps[len(steps)-1]) {
			return nil, false
		}
		steps = append(steps, n)
	}
	return steps, len(steps) == 0 || steps[len(steps)-1] == 100
}
