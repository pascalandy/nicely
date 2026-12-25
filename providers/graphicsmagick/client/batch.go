package client

import (
	"errors"
	"slices"
	"strings"
)

// batchOption is an option of a batch line, by the name that gm gives it.
type batchOption struct {
	check  func(string) bool
	encode bool
}

// batchOptions gives, for each command that a line can run, the options with a check of their value.
// Everything else could read a file, start a program, or write next to the outputs.
var batchOptions = map[string]map[string]batchOption{
	"convert":   named(transforms, lists),
	"composite": named(composing),
	"montage":   named(laying),
}

// lists holds the operations of combine on a whole list of images.
var lists = []option{
	{args: []string{"-append"}},
	{args: []string{"+append"}},
	{args: []string{"-average"}},
	{args: []string{"-flatten"}},
	{args: []string{"-mosaic"}},
	{args: []string{"-morph"}, check: integer(1, 1_000)},
	{args: []string{"-delay"}, check: integer(0, 65_535)},
	{args: []string{"-loop"}, check: integer(0, 65_535)},
	{args: []string{"-colorspace"}, check: oneOf("GRAY", "RGB")},
	{args: []string{"+repage"}},
}

func named(tables ...[]option) map[string]batchOption {
	all := map[string]batchOption{}
	for _, table := range tables {
		for _, o := range table {
			if o.name != "grayscale" {
				all[o.args[0]] = batchOption{o.check, o.encode}
			}
		}
	}
	return all
}

func batch(r Request) (job, error) {
	text, err := readScript(r.Inputs[0])
	if err != nil {
		return job{}, err
	}
	var s script
	number := 0
	for line := range strings.Lines(text) {
		number++
		words, err := split(line)
		if err != nil {
			return job{}, &ScriptError{number, err.Error()}
		}
		if len(words) == 0 {
			continue
		}
		if err := s.addLine(words, number); err != nil {
			return job{}, err
		}
	}
	return s.job(r.Inputs[0], "batch", renderBatch)
}

func (s *script) addLine(words []string, number int) error {
	refuse := func(detail string) error { return &ScriptError{number, detail} }
	options, ok := batchOptions[words[0]]
	if !ok {
		return refuse("a line starts with convert, composite, or montage")
	}
	last := len(words) - 1
	line := []word{{text: words[0]}}
	var encode []string
	images := 0
	for i := 1; i < last; i++ {
		if words[i] == "" {
			return refuse("a word is empty")
		}
		if !strings.ContainsRune("-+", rune(words[i][0])) {
			line = append(line, s.input(words[i]))
			images++
			continue
		}
		o, ok := options[words[i]]
		if !ok {
			return refuse("this option is not available in a script")
		}
		part := []string{words[i]}
		if o.check != nil {
			if i++; i >= last || !o.check(words[i]) {
				return refuse("an option has no valid value")
			}
			part = append(part, words[i])
		}
		if o.encode {
			encode = append(encode, part...)
			continue
		}
		for _, text := range part {
			line = append(line, word{text: text})
		}
	}
	if images == 0 || words[0] == "composite" && images != 2 && images != 3 {
		return refuse("the line reads another number of images")
	}
	out, err := s.output(words[last], encode, number)
	if err != nil {
		return err
	}
	s.lines = append(s.lines, append(line, out))
	return nil
}

// split reads a line as gm does with its Unix escapes: a backslash, single quotes, and double quotes.
func split(line string) ([]string, error) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") {
		return nil, nil
	}
	var words []string
	var current strings.Builder
	var quote rune
	inside, escaped := false, false
	for _, c := range line {
		switch {
		case escaped:
			current.WriteRune(c)
			escaped = false
		case c == '\\' && quote != '\'':
			escaped, inside = true, true
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			current.WriteRune(c)
		case c == '\'' || c == '"':
			quote, inside = c, true
		case c == ' ' || c == '\t':
			if inside {
				words = append(words, current.String())
				current.Reset()
			}
			inside = false
		default:
			current.WriteRune(c)
			inside = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("a quote or a backslash is open")
	}
	if inside {
		words = append(words, current.String())
	}
	return words, nil
}

// renderBatch quotes each word. No checked value and no private name holds a quote.
func renderBatch(lines [][]string) string {
	var b strings.Builder
	for _, line := range lines {
		quoted := slices.Clone(line)
		for i, w := range quoted {
			quoted[i] = "'" + w + "'"
		}
		b.WriteString(strings.Join(quoted, " ") + "\n")
	}
	return b.String()
}
