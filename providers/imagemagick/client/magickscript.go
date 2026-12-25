package client

import (
	"slices"
	"strings"
)

// scriptOptions gives the options of a script by the name that magick gives them, with a check of their value.
// Everything else could read a file, start a program, or write next to the outputs.
var scriptOptions = named(transforms, composing, []option{
	{args: []string{"-append"}},
	{args: []string{"+append"}},
	{args: []string{"-flatten"}},
	{args: []string{"-mosaic"}},
	{args: []string{"-coalesce"}},
	{args: []string{"-separate"}},
	{args: []string{"-combine"}},
	{args: []string{"-composite"}},
	{args: []string{"-reverse"}},
	{args: []string{"+clone"}},
	{args: []string{"+delete"}},
	{args: []string{"+repage"}},
	{args: []string{"+swap"}},
	{args: []string{"("}},
	{args: []string{")"}},
	{args: []string{"-morph"}, check: integer(1, 1_000)},
	{args: []string{"-evaluate-sequence"}, check: oneOf(operators...)},
	{args: []string{"-delete"}, check: oneOf("0--1")},
	{args: []string{"-delay"}, check: integer(0, 65_535)},
	{args: []string{"-loop"}, check: integer(0, 65_535)},
	{args: []string{"-colorspace"}, check: oneOf("Gray", "sRGB")},
	{args: []string{"-alpha"}, check: oneOf("on", "off", "remove", "set")},
})

func named(tables ...[]option) map[string]option {
	all := map[string]option{}
	for _, o := range slices.Concat(tables...) {
		// A flag that stands for a value of an option is no option of a script, and composite alone has these two.
		if o.name != "grayscale" && o.name != "opaque" && o.name != "dissolve" && o.name != "tile" {
			all[o.args[0]] = o
		}
	}
	return all
}

// magickScript reads the whole script, then writes a new one that holds only what the client checked.
func magickScript(r Request) (job, error) {
	text, err := readScript(r.Inputs[0])
	if err != nil {
		return job{}, err
	}
	tokens, err := tokenize(text)
	if err != nil {
		return job{}, err
	}
	var s script
	settings := map[string][]string{}
	depth := 0
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		refuse := func(detail string) (job, error) { return job{}, &ScriptError{t.line, detail} }
		o, known := scriptOptions[t.text]
		switch t.text {
		case "(":
			depth++
		case ")":
			depth--
		}
		if depth < 0 {
			return refuse("a parenthesis has no partner")
		}
		takesFile := t.text == "-read" || t.text == "-write"
		switch {
		case t.text == "":
			return refuse("a word is empty")
		case !known && !takesFile && strings.ContainsRune("-+(){}", rune(t.text[0])):
			return refuse("this option is not available in a script")
		case !known && !takesFile:
			s.lines = append(s.lines, []word{{text: "-read"}, s.input(t.text)})
			continue
		case known && o.check == nil:
			if o.encode {
				settings[t.text] = []string{t.text}
				continue
			}
			s.lines = append(s.lines, []word{{text: t.text}})
			continue
		}
		if i++; i == len(tokens) {
			return refuse("the last option has no value")
		}
		value := tokens[i].text
		number, unit := strings.CutSuffix(value, o.unit)
		switch {
		case takesFile && value == "":
			return refuse("a file name is empty")
		case t.text == "-read":
			s.lines = append(s.lines, []word{{text: "-read"}, s.input(value)})
		case t.text == "-write":
			var encode []string
			for _, e := range transforms {
				encode = append(encode, settings[e.args[0]]...)
			}
			out, err := s.output(value, encode, t.line)
			if err != nil {
				return job{}, err
			}
			s.lines = append(s.lines, []word{{text: "-write"}, out})
		case !unit || !o.check(number):
			return refuse("an option has no valid value")
		case o.encode:
			settings[t.text] = []string{t.text, value}
		default:
			s.lines = append(s.lines, []word{{text: t.text}, {text: value}})
		}
	}
	if depth > 0 {
		return job{}, &ScriptError{tokens[len(tokens)-1].line, "a parenthesis has no partner"}
	}
	return s.job(r.Inputs[0], "script", renderScript)
}

type token struct {
	text string
	line int
}

// tokenize reads the words of a script as magick does: a line end is a space, and a # before a word starts a note.
func tokenize(text string) ([]token, error) {
	var all []token
	var current strings.Builder
	var quote rune
	inside, escaped, note := false, false, false
	line, start := 1, 1
	for _, c := range text + "\n" {
		if !inside {
			start = line
		}
		switch {
		case note:
			note = c != '\n'
		case escaped:
			// A backslash at a line end joins the lines, and adds no word.
			if escaped = false; c != '\n' {
				current.WriteRune(c)
				inside = true
			}
		case c == '\\' && quote != '\'':
			escaped = true
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			current.WriteRune(c)
		case c == '\'' || c == '"':
			quote, inside = c, true
		case strings.ContainsRune(" \t\r\n", c):
			if inside {
				all = append(all, token{current.String(), start})
				current.Reset()
			}
			inside = false
		case c == '#' && !inside:
			note = true
		default:
			current.WriteRune(c)
			inside = true
		}
		if c == '\n' {
			line++
		}
	}
	if quote != 0 || escaped || inside {
		return nil, &ScriptError{start, "a quote or a backslash is open"}
	}
	return all, nil
}

// renderScript quotes each word. No checked value and no private name holds a quote.
func renderScript(lines [][]string) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("'" + strings.Join(line, "' '") + "'\n")
	}
	return b.String()
}
