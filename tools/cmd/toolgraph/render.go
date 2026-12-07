package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"text/template"
)

const (
	// signature ends each issue body, as the first bodies of Epic #520 did.
	signature = "by Fable-5.2 via Claude Code"
	// legendTitle is the README section that ends each issue body, so the evidence marks have one source.
	legendTitle = "## How to read the evidence"
)

//go:embed collection.tmpl
var collectionText string

//go:embed epic.tmpl
var epicText string

var bodies = template.Must(template.New("bodies").Funcs(template.FuncMap{"cell": cell, "issue": issueCell}).
	Parse(`{{define "collection"}}` + collectionText + `{{end}}{{define "epic"}}` + epicText + `{{end}}`))

// collectionTitle is the title of a collection's issue. It finds an issue whose number the graph does not hold yet.
func collectionTitle(c collection) string {
	return fmt.Sprintf("Collection `%s`: candidate tools to distill", c.id)
}

// mainTools returns the tools whose main collection is id, the first entry of their collections.
// A tool appears in the issue of that collection only.
func (g graph) mainTools(id string) []tool {
	var tools []tool
	for _, t := range g.tools {
		if len(t.Collections) > 0 && t.Collections[0] == id {
			tools = append(tools, t)
		}
	}
	return tools
}

// collectionBody renders the issue of one collection: its sentence, its tools, its notes, and the legend.
func (g graph) collectionBody(c collection, legend string) (string, error) {
	type row struct{ Name, Kind, Evidence, Status string }
	tools := g.mainTools(c.id)
	var rows []row
	for _, t := range tools {
		rows = append(rows, row{t.name, t.Kind, t.Evidence, t.Status})
	}
	return render("collection", struct {
		collection
		ID, Kinds, Legend, Signature string
		Tools                        []row
	}{c, c.id, tally(tools, kinds, func(t tool) string { return t.Kind }), legend, signature, rows})
}

// epicBody renders the Epic: one row per collection, with its issue once the graph names it.
func (g graph) epicBody(legend string) (string, error) {
	type row struct {
		collection
		ID    string
		Tools int
	}
	var rows []row
	for _, c := range g.collections {
		rows = append(rows, row{c, c.id, len(g.mainTools(c.id))})
	}
	return render("epic", struct {
		Collections       []row
		Tools             int
		Legend, Signature string
	}{rows, len(g.tools), legend, signature})
}

func render(name string, data any) (string, error) {
	var b strings.Builder
	if err := bodies.ExecuteTemplate(&b, name, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// readLegend returns the legendTitle section of the README beside the graph, up to the next section.
func readLegend(fsys fs.FS) (string, error) {
	file := path.Join(path.Dir(graphFile), "README.md")
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return "", err
	}
	_, after, found := strings.Cut("\n"+string(data), "\n"+legendTitle+"\n")
	section, _, _ := strings.Cut(after, "\n## ")
	if !found || strings.TrimSpace(section) == "" {
		return "", fmt.Errorf("%s lacks the section %q, which each issue quotes", file, legendTitle)
	}
	return legendTitle + "\n\n" + strings.TrimSpace(section), nil
}

// cell keeps a value in one cell of a Markdown table.
func cell(value string) string {
	return strings.ReplaceAll(value, "|", `\|`)
}

// issueCell links the issue of a collection, or says that none exists yet.
func issueCell(issue int) string {
	if issue == 0 {
		return "pending"
	}
	return fmt.Sprintf("#%d", issue)
}
