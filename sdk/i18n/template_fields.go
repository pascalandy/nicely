package i18n

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/template"
	"text/template/parse"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
)

// parsedEntry holds one validated catalog entry and its template field sets.
type parsedEntry struct {
	msg        *goi18n.Message
	forms      Forms
	union      map[string]bool
	formFields map[string]map[string]bool
	hasPlural  bool
}

// numberFields holds the names of the fields that carry a number: Count,
// which Printer.N fills, and N, which Printer.Size and Printer.Duration fill.
var numberFields = []string{"Count", "N"}

func isNumberField(name string) bool { return slices.Contains(numberFields, name) }

func parseEntry(file, id string, entry map[string]any) (parsedEntry, []string) {
	m, err := goi18n.NewMessage(entry)
	if err != nil {
		return parsedEntry{}, []string{fmt.Sprintf("%s: %s is not a message: %v", file, id, err)}
	}
	if m.Other == "" {
		return parsedEntry{}, []string{fmt.Sprintf("%s: %s has no other form", file, id)}
	}
	forms := formsFromMessage(m)
	pe := parsedEntry{
		msg:        m,
		forms:      forms,
		union:      map[string]bool{},
		formFields: map[string]map[string]bool{},
		hasPlural:  strings.TrimSpace(m.One) != "",
	}
	var findings []string
	for _, name := range allPluralForms {
		val := forms.get(name)
		if val == "" {
			continue
		}
		tmpl, err := template.New("").Delims(m.LeftDelim, m.RightDelim).Parse(val)
		if err != nil {
			findings = append(findings, fmt.Sprintf("%s: %s has a %s form that does not parse: %v", file, id, name, err))
			continue
		}
		fields := map[string]bool{}
		for _, t := range tmpl.Templates() {
			collectFields(t.Root, fields)
		}
		pe.formFields[name] = fields
		for f := range fields {
			pe.union[f] = true
		}
	}
	return pe, findings
}

func checkTemplateFields(file, id string, enUnion map[string]bool, pe parsedEntry, spec PluralSpec) []string {
	var findings []string
	for _, field := range slices.Sorted(maps.Keys(pe.union)) {
		if !enUnion[field] {
			findings = append(findings, fmt.Sprintf("%s: %s uses unknown template field .%s", file, id, field))
		}
	}
	for _, field := range slices.Sorted(maps.Keys(enUnion)) {
		if !pe.union[field] {
			findings = append(findings, fmt.Sprintf("%s: %s lacks template field .%s", file, id, field))
		}
	}
	findings = append(findings, checkPerFormFields(file, id, enUnion, pe.formFields, spec)...)
	return findings
}

func checkPerFormFields(file, id string, expected map[string]bool, formFields map[string]map[string]bool, spec PluralSpec) []string {
	var findings []string
	for _, form := range allPluralForms {
		fields, present := formFields[form]
		if !present {
			continue
		}
		for _, field := range slices.Sorted(maps.Keys(expected)) {
			if fields[field] {
				continue
			}
			if isNumberField(field) && (form == "zero" || (form == "one" && spec.OneIsExactOne)) {
				continue
			}
			findings = append(findings, fmt.Sprintf("%s: %s (%s) lacks template field .%s", file, id, form, field))
		}
	}
	return findings
}

// collectFields records every field name referenced anywhere inside node.
func collectFields(node parse.Node, out map[string]bool) {
	var nodes []parse.Node
	switch n := node.(type) {
	case *parse.FieldNode:
		if len(n.Ident) > 0 {
			out[strings.Join(n.Ident, ".")] = true
		}
	case *parse.VariableNode:
		if len(n.Ident) > 1 {
			out[strings.Join(n.Ident[1:], ".")] = true
		}
	case *parse.ChainNode:
		if len(n.Field) > 0 {
			out[strings.Join(n.Field, ".")] = true
		}
		nodes = []parse.Node{n.Node}
	case *parse.ListNode:
		if n != nil {
			nodes = n.Nodes
		}
	case *parse.ActionNode:
		nodes = []parse.Node{n.Pipe}
	case *parse.PipeNode:
		if n != nil {
			for _, c := range n.Cmds {
				nodes = append(nodes, c)
			}
		}
	case *parse.CommandNode:
		nodes = n.Args
	case *parse.IfNode:
		nodes = []parse.Node{n.Pipe, n.List, n.ElseList}
	case *parse.RangeNode:
		nodes = []parse.Node{n.Pipe, n.List, n.ElseList}
	case *parse.WithNode:
		nodes = []parse.Node{n.Pipe, n.List, n.ElseList}
	case *parse.TemplateNode:
		nodes = []parse.Node{n.Pipe}
	}
	for _, n := range nodes {
		collectFields(n, out)
	}
}
