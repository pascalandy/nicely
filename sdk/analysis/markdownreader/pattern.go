package markdownreader

import (
	"regexp/syntax"
	"slices"
	"strings"
)

func matchesMarker(pattern string) bool {
	re, err := syntax.Parse(pattern, syntax.Perl)
	return err == nil && markerPrefix([]*syntax.Regexp{re}, "")
}

// Only literals can supply a marker. Keep the suffix of a group for its alternatives.
func markerPrefix(nodes []*syntax.Regexp, prefix string) bool {
	for len(nodes) > 0 {
		node := nodes[0]
		nodes = nodes[1:]
		switch node.Op {
		case syntax.OpBeginLine, syntax.OpBeginText, syntax.OpEmptyMatch:
			continue
		case syntax.OpConcat, syntax.OpCapture:
			nodes = slices.Concat(node.Sub, nodes)
			continue
		case syntax.OpAlternate:
			for _, branch := range node.Sub {
				if markerPrefix(slices.Concat([]*syntax.Regexp{branch}, nodes), prefix) {
					return true
				}
			}
			return false
		}
		part := markerPart(node)
		if part == "" {
			return false
		}
		prefix = strings.TrimLeft(prefix+part, " \t")
		if strings.HasPrefix(prefix, "```") || strings.HasPrefix(prefix, "~~~") {
			return true
		}
		if i := strings.IndexAny(prefix, " \t"); i >= 0 {
			return i >= 2 && i <= 6 && strings.Trim(prefix[:i], "#") == ""
		}
		if len(prefix) > 6 || strings.Trim(prefix, "#~`") != "" {
			return false
		}
	}
	return false
}

// A variable hash run can distinguish a heading reader from a single shell comment.
// A fence must require three markers. A whitespace class can supply only a blank.
func markerPart(node *syntax.Regexp) string {
	minRun, maxRun := 1, 1
	switch node.Op {
	case syntax.OpPlus:
		maxRun = -1
	case syntax.OpStar:
		minRun, maxRun = 0, -1
	case syntax.OpQuest:
		minRun = 0
	case syntax.OpRepeat:
		minRun, maxRun = node.Min, node.Max
	case syntax.OpLiteral:
		return string(node.Rune)
	case syntax.OpCharClass:
		for _, r := range node.Rune {
			if !strings.ContainsRune(" \t\n\r\f", r) {
				return ""
			}
		}
		return " "
	default:
		return ""
	}
	atom := node.Sub[0]
	if atom.Op == syntax.OpCharClass {
		return markerPart(atom)
	}
	if atom.Op != syntax.OpLiteral || len(atom.Rune) != 1 {
		return ""
	}
	c := string(atom.Rune)
	switch c {
	case " ", "\t":
		return " "
	case "#":
		if maxRun == 1 {
			return "#"
		}
		if minRun > 0 {
			return "##"
		}
	case "~", "`":
		return strings.Repeat(c, min(minRun, 3))
	}
	return ""
}
