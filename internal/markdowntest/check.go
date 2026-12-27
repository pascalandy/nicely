// Package markdowntest exercises every repository reader against the same Markdown containers.
package markdowntest

import (
	"strings"
	"testing"
)

// Cases maps each reader function to an item it must recognize only when visible.
type Cases map[string]struct {
	Item string
	Sees func(string) bool
}

func (cases Cases) Check(t *testing.T) {
	t.Helper()
	for reader, c := range cases {
		t.Run(reader, func(t *testing.T) {
			item := strings.TrimSpace(c.Item)
			if !c.Sees(item + "\n") {
				t.Fatal("missed the visible item")
			}
			indent := func(prefix string) string { return prefix + strings.ReplaceAll(item, "\n", "\n"+prefix) }
			for name, hidden := range map[string]string{
				"comment":     "<!--\n" + item + "\n-->",
				"backticks":   "````md\n" + item + "\n````",
				"tildes":      "~~~~md\n" + item + "\n~~~~",
				"indented":    indent("    "),
				"list":        "1. Example\n\n    ~~~~md\n" + indent("    ") + "\n   ~~~~",
				"quote":       "> ~~~~md\n" + indent("> ") + "\n> ~~~~",
				"frontmatter": "---\nexample: |\n  ~~~\n" + indent("  ") + "\n---",
			} {
				t.Run(name, func(t *testing.T) {
					if c.Sees(hidden + "\n") {
						t.Error("counted a hidden item")
					}
					if !c.Sees(hidden + "\n\n" + item + "\n") {
						t.Error("missed the item after the example")
					}
				})
			}
		})
	}
}
