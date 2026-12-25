package client

import (
	"regexp"
	"strings"
)

const cssString = `"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`

// cssPart finds comments, namespaces, fonts, imports, addresses, other strings, and the ends of blocks.
var cssPart = regexp.MustCompile(`(?is)/\*.*?\*/|@namespace[^;]*;|@font-face|@import\s+(?:url\(\s*)?(` + cssString + `)|url\(\s*(` + cssString + `|[^"'\s)][^)]*)\s*\)|` + cssString + `|\}`)

// css counts the addresses of a stylesheet.
func (c *Contents) css(text string) {
	c.dropsRule = c.dropsRule || dropsRule(text)
	font := false
	for _, part := range cssPart.FindAllStringSubmatch(text, -1) {
		address := strings.Trim(part[1]+part[2], `"' `)
		switch {
		case part[1] != "":
			c.sheet(address)
		case part[2] != "" && font:
			c.refer(&c.Fonts, address)
		case part[2] != "":
			c.refer(&c.Images, address)
		case strings.EqualFold(part[0], "@font-face"):
			font = true
		case part[0] == "}":
			font = false
		}
	}
}

var (
	cssHidden = regexp.MustCompile(`(?s)/\*.*?\*/|` + cssString)
	fontRule  = regexp.MustCompile(`(?i)@font-face\s*\{[^{}]*\}`)
	// nextName skips to the first name, block, or end after a font rule.
	nextName = regexp.MustCompile(`^[^\[{(}@#A-Za-z_\\\x{80}-\x{10ffff}-]*([\[{(]|[A-Za-z_\\\x{80}-\x{10ffff}-][\w\\\x{80}-\x{10ffff}-]*\()`)
)

// dropsRule reports a rule that monolith empties with --no-fonts. After a font rule, it skips each block up to the
// next plain name, such as the block of *{color:red}, as sources/monolith-inputs.txt shows for star.html.
func dropsRule(text string) bool {
	text = cssHidden.ReplaceAllString(text, " ")
	for _, at := range fontRule.FindAllStringIndex(text, -1) {
		if nextName.MatchString(text[at[1]:]) {
			return true
		}
	}
	return false
}
