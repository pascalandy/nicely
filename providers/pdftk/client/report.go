package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Page is one page of a document. Rect is its media box as pdftk prints it.
type Page struct {
	Number   int     `json:"page"`
	Rotation int     `json:"rotation"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	rect     string
}

// Entry is one key of the Info dictionary.
type Entry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Bookmark is one line of the outline. Page is 0 when it leads to no page.
type Bookmark struct {
	Title string `json:"title"`
	Level int    `json:"level"`
	Page  int    `json:"page"`
}

// Label starts a new numbering of the pages at Page.
type Label struct {
	Page   int    `json:"page"`
	Start  int    `json:"start"`
	Prefix string `json:"prefix"`
	Style  string `json:"style"`
}

// Report is what dump_data_utf8 says about a document.
type Report struct {
	Info       []Entry
	IDs        []string
	Bookmarks  []Bookmark
	Labels     []Label
	Pages      []Page
	Restricted bool
}

func (r Report) lostBookmarks() (n int) {
	for _, b := range r.Bookmarks {
		if b.Page == 0 {
			n++
		}
	}
	return n
}

type record struct {
	kind   string
	fields map[string][]string
}

func (r record) text(key string) string {
	if v := r.fields[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// number returns -1 for a missing or malformed number.
func (r record) number(key string) int {
	n, err := strconv.Atoi(r.text(key))
	if err != nil {
		return -1
	}
	return n
}

// lists holds the keys that one record repeats. Any other key counts once.
var lists = []string{"FieldStateOption", "FieldStateOptionDisplay"}

// records splits a report into its records. pdftk prints a line break of a value as it is, so a value can hold lines
// that look like a part of the report. Three kinds of line continue the value before them:
//   - a line without a key
//   - a key that comes again later in the record
//   - a key out of the order of keys, which is the order in which pdftk prints them
func records(text string, begins func(line, next string) (string, bool), keys []string) []record {
	type entry struct{ key, value string }
	var out []record
	kind, entries := "", []entry{}
	flush := func() {
		r := record{kind, map[string][]string{}}
		last, place := map[string]int{}, 0
		for i, e := range entries {
			at := slices.Index(keys, e.key)
			if at >= place || slices.Contains(lists, e.key) {
				last[e.key], place = i, max(place, at)
			}
		}
		holder := ""
		for i, e := range entries {
			held := r.fields[holder]
			if len(held) > 0 && (e.key == "" || last[e.key] != i && !slices.Contains(lists, e.key)) {
				line := e.value
				if e.key != "" {
					line = e.key + ": " + e.value
				}
				held[len(held)-1] += "\n" + line
				continue
			}
			r.fields[e.key], holder = append(r.fields[e.key], e.value), e.key
		}
		out = append(out, r)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, line := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		if name, ok := begins(line, next); ok {
			flush()
			kind, entries = name, nil
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		if slices.Contains(keys, key) {
			entries = append(entries, entry{key, strings.TrimPrefix(value, " ")})
		} else {
			entries = append(entries, entry{"", line})
		}
	}
	flush()
	return out
}

// firstKeys gives the key that starts each kind of record.
var firstKeys = map[string]string{"Info": "InfoKey", "Bookmark": "BookmarkTitle", "PageMedia": "PageMediaNumber", "PageLabel": "PageLabelNewIndex"}

var reportKeys = []string{
	"InfoKey", "InfoValue", "PdfID0", "PdfID1", "NumberOfPages", "BookmarkTitle", "BookmarkLevel", "BookmarkPageNumber",
	"PageMediaNumber", "PageMediaRotation", "PageMediaRect", "PageMediaDimensions", "PageMediaCropRect",
	"PageLabelNewIndex", "PageLabelStart", "PageLabelPrefix", "PageLabelNumStyle",
}

func parseReport(text string) (Report, error) {
	var out Report
	counts := []string{}
	list := records(text, func(line, next string) (string, bool) {
		kind, ok := strings.CutSuffix(line, "Begin")
		return kind, ok && firstKeys[kind] != "" && strings.HasPrefix(next, firstKeys[kind]+":")
	}, reportKeys)
	for _, r := range list {
		counts = append(counts, r.fields["NumberOfPages"]...)
		for _, key := range []string{"PdfID0", "PdfID1"} {
			out.IDs = append(out.IDs, r.fields[key]...)
		}
		switch r.kind {
		case "Info":
			out.Info = append(out.Info, Entry{r.text("InfoKey"), r.text("InfoValue")})
		case "Bookmark":
			b := Bookmark{r.text("BookmarkTitle"), r.number("BookmarkLevel"), r.number("BookmarkPageNumber")}
			if b.Level < 1 || b.Page < 0 {
				return Report{}, broken("a bookmark of the report is malformed")
			}
			out.Bookmarks = append(out.Bookmarks, b)
		case "PageLabel":
			l := Label{r.number("PageLabelNewIndex"), r.number("PageLabelStart"), r.text("PageLabelPrefix"), r.text("PageLabelNumStyle")}
			if l.Page < 1 || l.Start < 0 {
				return Report{}, broken("a page label of the report is malformed")
			}
			out.Labels = append(out.Labels, l)
		case "PageMedia":
			p, err := parsePage(r)
			if err != nil || p.Number != len(out.Pages)+1 {
				return Report{}, broken("a page of the report is malformed")
			}
			out.Pages = append(out.Pages, p)
		}
	}
	if len(out.Pages) == 0 || !slices.Contains(counts, strconv.Itoa(len(out.Pages))) {
		return Report{}, broken("the report has no complete page list")
	}
	return out, nil
}

func parsePage(r record) (Page, error) {
	p := Page{Number: r.number("PageMediaNumber"), Rotation: r.number("PageMediaRotation"), rect: r.text("PageMediaRect")}
	width, height, _ := strings.Cut(r.text("PageMediaDimensions"), " ")
	var err1, err2 error
	// pdftk separates thousands with a comma.
	p.Width, err1 = strconv.ParseFloat(strings.ReplaceAll(width, ",", ""), 64)
	p.Height, err2 = strconv.ParseFloat(strings.ReplaceAll(height, ",", ""), 64)
	if err1 != nil || err2 != nil || p.Rotation < 0 || p.rect == "" {
		return p, broken("a page of the report is malformed")
	}
	return p, nil
}

// Field is one field of a form.
type Field struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Value     string   `json:"value"`
	Label     string   `json:"label"`
	Flags     int      `json:"flags"`
	MaxLength int      `json:"max_length"`
	Options   []string `json:"options"`
}

var fieldKeys = []string{
	"FieldType", "FieldName", "FieldNameAlt", "FieldFlags", "FieldValue", "FieldValueDefault", "FieldJustification",
	"FieldStyleDefault", "FieldValueRichText", "FieldMaxLength", "FieldStateOption", "FieldStateOptionDisplay",
}

// separator reports a new item. A value can hold the line too, so the first key of an item must follow.
func separator(first string) func(line, next string) (string, bool) {
	return func(line, next string) (string, bool) {
		return "item", line == "---" && strings.HasPrefix(next, first+":")
	}
}

func parseFields(text string) ([]Field, error) {
	list := []Field{}
	for _, r := range records(text, separator("FieldType"), fieldKeys)[1:] {
		f := Field{
			Name: r.text("FieldName"), Type: r.text("FieldType"), Value: r.text("FieldValue"), Label: r.text("FieldNameAlt"),
			Flags: r.number("FieldFlags"), MaxLength: max(0, r.number("FieldMaxLength")), Options: r.fields["FieldStateOption"],
		}
		if f.Type == "" || f.Flags < 0 || len(r.fields["FieldMaxLength"]) > 0 && r.number("FieldMaxLength") < 0 {
			return nil, broken("a form field of the report is malformed")
		}
		if f.Options == nil {
			f.Options = []string{}
		}
		list = append(list, f)
	}
	if len(list) == 0 && strings.TrimSpace(text) != "" {
		return nil, broken("the field report is malformed")
	}
	return list, nil
}

// Annotation is one annotation. pdftk gives an action only for a link.
type Annotation struct {
	Page   int       `json:"page"`
	Type   string    `json:"type"`
	Rect   []float64 `json:"rect"`
	Action string    `json:"action"`
	URI    string    `json:"uri"`
}

var (
	annotationKeys = []string{"NumberOfPages", "AnnotSubtype", "AnnotRect", "AnnotPageNumber", "AnnotActionSubtype", "AnnotActionURI"}
	blanks         = regexp.MustCompile(` +`)
)

func parseAnnotations(text string) ([]Annotation, error) {
	all := records(text, separator("AnnotSubtype"), annotationKeys)
	if all[0].number("NumberOfPages") < 1 {
		return nil, broken("the annotation report is malformed")
	}
	list := []Annotation{}
	for _, r := range all[1:] {
		a := Annotation{Page: r.number("AnnotPageNumber"), Type: r.text("AnnotSubtype"), Action: r.text("AnnotActionSubtype"), URI: r.text("AnnotActionURI")}
		for _, side := range blanks.Split(r.text("AnnotRect"), -1) {
			n, err := strconv.ParseFloat(side, 64)
			if err != nil {
				return nil, broken("an annotation of the report is malformed")
			}
			a.Rect = append(a.Rect, n)
		}
		if a.Page < 1 || a.Type == "" || len(a.Rect) != 4 {
			return nil, broken("an annotation of the report is malformed")
		}
		list = append(list, a)
	}
	return list, nil
}
