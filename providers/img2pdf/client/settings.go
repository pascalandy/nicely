package client

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

var infoKeys = map[string]string{
	"title": "Title", "author": "Author", "creator": "Creator", "producer": "Producer",
	"subject": "Subject", "keywords": "Keywords", "creationdate": "CreationDate", "moddate": "ModDate",
}

var catalogLines = map[string]string{
	"viewer-panes=outlines":             "/NonFullScreenPageMode /UseOutlines",
	"viewer-panes=thumbs":               "/NonFullScreenPageMode /UseThumbs",
	"viewer-fit-window=true":            "/FitWindow true",
	"viewer-center-window=true":         "/CenterWindow true",
	"viewer-fullscreen=true":            "/PageMode /FullScreen",
	"viewer-page-layout=single":         "/PageLayout /SinglePage",
	"viewer-page-layout=onecolumn":      "/PageLayout /OneColumn",
	"viewer-page-layout=twocolumnleft":  "/PageLayout /TwoColumnLeft",
	"viewer-page-layout=twocolumnright": "/PageLayout /TwoColumnRight",
	"viewer-page-layout=twopageleft":    "/PageLayout /TwoPageLeft",
	"viewer-page-layout=twopageright":   "/PageLayout /TwoPageRight",
}

// Settings lists each flag whose effect is a line of the PDF. An answer tells which of them the PDF holds.
var Settings = []string{
	"title", "author", "creator", "producer", "subject", "keywords", "creationdate", "moddate",
	"viewer-panes", "viewer-initial-page", "viewer-magnification", "viewer-page-layout",
	"viewer-fit-window", "viewer-center-window", "viewer-fullscreen",
}

// pdfString writes a text as a PDF string: ASCII, or UTF-16 with a byte order mark.
func pdfString(text string) string {
	for _, r := range text {
		if r < 0x80 {
			continue
		}
		wide := []byte{0xfe, 0xff}
		for _, unit := range utf16.Encode([]rune(text)) {
			wide = append(wide, byte(unit>>8), byte(unit))
		}
		text = string(wide)
		break
	}
	return "(" + strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(text) + ")"
}

// applied reads each requested setting back, and fails when the PDF lacks one.
func (l layout) applied(d Facts) (map[string]bool, error) {
	found := map[string]bool{}
	for _, name := range Settings {
		value := l.flags[name]
		if value == "" || value == "false" && slices.Contains(switches, name) {
			continue
		}
		if found[name] = l.holds(d, name, value); !found[name] {
			return found, fmt.Errorf("the PDF lacks the value of --%s", name)
		}
	}
	return found, nil
}

func (l layout) holds(d Facts, name, value string) bool {
	if key, info := infoKeys[name]; info {
		if date, ok := parseDate(value); ok && strings.HasSuffix(name, "date") {
			value = date.Format("D:20060102150405Z")
		}
		// A character of UTF-16 can hold the byte of a line end, so the whole line is compared.
		return strings.Contains(d.info.dict, "\n    /"+key+" "+pdfString(value)+"\n")
	}
	if line, fixed := catalogLines[name+"="+value]; fixed {
		return strings.Contains(d.catalog.dict, line+"\n")
	}
	action := strings.Fields(strings.Trim(d.catalog.get("OpenAction"), "[]"))
	if len(action) < 4 {
		return false
	}
	switch name {
	case "viewer-initial-page":
		n, err := strconv.Atoi(value)
		return err == nil && n >= 1 && n <= len(d.pages) && action[0] == strconv.Itoa(d.pages[n-1].object)
	case "viewer-magnification":
		if fit, named := map[string]string{"fit": "/Fit", "fith": "/FitH", "fitbh": "/FitBH"}[value]; named {
			return action[3] == fit
		}
		want, errWant := strconv.ParseFloat(value, 64)
		got, errGot := strconv.ParseFloat(action[len(action)-1], 64)
		return errWant == nil && errGot == nil && action[3] == "/XYZ" && want-got < 0.0001 && got-want < 0.0001
	}
	return false
}
