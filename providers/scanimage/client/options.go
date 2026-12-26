package client

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Setting is one option of the scanner with its value. A button has no value.
type Setting struct {
	Name, Value string
	HasValue    bool
}

// Adjustment is a value that the scanner changed.
type Adjustment struct{ Option, Requested, Used string }

// Option is one option of a scanner. State is active, inactive, hardware, read-only, or advanced.
type Option struct {
	Name, Group, Description, Syntax, State string
	// Value is the current value, when HasValue is set.
	Value    string
	HasValue bool
	// Choices holds the accepted values of a list.
	Choices []string
}

// ownOptions are the options of scanimage itself, which --set never reaches.
var ownOptions = []string{
	"device-name", "format", "icc-profile", "list-devices", "formatted-device-list", "batch", "batch-start", "batch-count",
	"batch-increment", "batch-double", "batch-print", "batch-prompt", "accept-md5-only", "progress", "output-file",
	"dont-scan", "test", "all-options", "help", "verbose", "buffer-size", "version",
}

var (
	optionName = regexp.MustCompile(`^(?:[ltxy]|[A-Za-z0-9][A-Za-z0-9_-]+)$`)
	rounded    = regexp.MustCompile(`^rounded value of (\S+) from (\S+) to (\S+)$`)
	optionLine = regexp.MustCompile(`^    (?:-([a-z])|--([^\s\[=]+))(.*)$`)
	stateEnd   = regexp.MustCompile(` \[(inactive|hardware|read-only|advanced)\]$`)
	unitEnd    = regexp.MustCompile(`(?:pel|bit|mm|dpi|%|us)?(?:,\.\.\.)?$`)
)

// ParseSettings reads name=value pairs, and the name of a button alone.
func ParseSettings(pairs []string) ([]Setting, error) {
	var settings []Setting
	for _, pair := range pairs {
		name, value, has := strings.Cut(pair, "=")
		switch {
		case !optionName.MatchString(name), strings.ContainsRune(value, 0):
			return nil, invalid("setting", pair)
		case slices.Contains(ownOptions, name):
			return nil, invalid("own_option", name)
		case len(name) == 1 && !has:
			return nil, invalid("setting", pair)
		}
		settings = append(settings, Setting{name, value, has})
	}
	return settings, nil
}

func (t Target) args() []string {
	args := []string{"--device-name=" + t.Device}
	for _, s := range t.Settings {
		switch {
		case len(s.Name) == 1:
			args = append(args, "-"+s.Name, s.Value)
		case s.HasValue:
			args = append(args, "--"+s.Name+"="+s.Value)
		default:
			args = append(args, "--"+s.Name)
		}
	}
	return args
}

// mostOf holds the largest number of the options without a range. A larger one becomes another number without a word.
var mostOf = map[string]float64{"<int>": math.MaxInt32, "<float>": math.MaxInt16}

var numberText = regexp.MustCompile(`^\s*([+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)(pel|bit|mm|cm|in|dpi|%|us)?$`)

// number reads a value with its unit, as scanimage does. A length is in millimeters.
func number(text string) (float64, bool) {
	m := numberText.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	switch m[2] {
	case "cm":
		n *= 10
	case "in":
		n *= 25.4
	}
	return n, err == nil || math.IsInf(n, 0)
}

// known refuses a setting that the scanner does not list, because scanimage also accepts a short form.
// It also refuses a wrong use of an option with or without a value.
func known(settings []Setting, options []Option) error {
	for _, s := range settings {
		at := slices.IndexFunc(options, func(o Option) bool { return o.Name == s.Name })
		if at < 0 {
			return &Error{Code: CodeOptionInvalid, Reason: "option_unknown", Value: s.Name}
		}
		syntax := options[at].Syntax
		n, numeric := number(s.Value)
		switch most := mostOf[syntax]; {
		case !s.HasValue && syntax != "" && !strings.HasPrefix(syntax, "[="):
			// scanimage would take the next argument as the value.
			return &Error{Code: CodeOptionInvalid, Reason: "option_value", Value: s.Name}
		case s.HasValue && syntax == "":
			return &Error{Code: CodeOptionInvalid, Reason: "option_button", Value: s.Name}
		case most > 0 && numeric && math.Abs(n) > most:
			return &Error{Code: CodeOptionInvalid, Reason: "option_overflow", Value: s.Name + "=" + s.Value}
		}
	}
	return nil
}

// edges maps the names of SANE for the scan area to those of the command line.
var edges = map[string]string{"tl-x": "l", "tl-y": "t", "br-x": "x", "br-y": "y"}

// adjustments reads the values that the scanner changed. It refuses a number that overflowed,
// because the scanner then uses a value far from the request.
func adjustments(stderr []byte, settings []Setting) ([]Adjustment, error) {
	list := []Adjustment{}
	for _, text := range messages(stderr) {
		m := rounded.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		name := m[1]
		if short, edge := edges[name]; edge {
			name = short
		}
		a := Adjustment{Option: name, Requested: m[2], Used: m[3]}
		for _, s := range settings {
			if s.Name == name {
				a.Requested = s.Value
			}
		}
		asked, numeric := number(a.Requested)
		read, readErr := strconv.ParseFloat(m[2], 64)
		// x and y are read as the far edge, which includes l and t.
		if numeric && readErr == nil && (name != "x" && name != "y" || read < 0 && asked > 0) && math.Abs(asked-read) > 1+math.Abs(asked)/100 {
			return nil, &Error{Code: CodeOptionInvalid, Reason: "option_overflow", Value: name + "=" + a.Requested}
		}
		list = append(list, a)
	}
	return list, nil
}

// parseOptions reads the text of scanimage -A, as print_option of its source writes it.
func parseOptions(stdout []byte) ([]Option, error) {
	text := strings.ToValidUTF8(string(stdout), "\uFFFD")
	_, body, found := strings.Cut(text, "\nAll options specific to device `")
	if !found {
		return nil, runtimeError("unknown list of options")
	}
	_, body, _ = strings.Cut(body, "\n")
	options, group := []Option{}, ""
	for line := range strings.Lines(body) {
		line = strings.TrimSuffix(line, "\n")
		switch m := optionLine.FindStringSubmatch(line); {
		case strings.TrimSpace(line) == "":
		case strings.HasPrefix(line, "        "):
			if len(options) == 0 {
				return nil, runtimeError("unknown list of options")
			}
			last := &options[len(options)-1]
			last.Description = strings.TrimSpace(last.Description + " " + strings.TrimSpace(line))
		case m != nil:
			o := Option{Name: m[1] + m[2], Group: group, State: "active"}
			o.read(m[3])
			options = append(options, o)
		case strings.HasPrefix(line, "  ") && strings.HasSuffix(line, ":"):
			group = strings.TrimSuffix(strings.TrimSpace(line), ":")
		default:
			return nil, runtimeError("unknown list of options")
		}
	}
	return options, nil
}

// read splits the end of an option line into its accepted values, its value, and its state.
func (o *Option) read(rest string) {
	if m := stateEnd.FindStringSubmatch(rest); m != nil {
		o.State, rest = m[1], strings.TrimSuffix(rest, m[0])
	}
	if at := strings.LastIndex(rest, " ["); at >= 0 && strings.HasSuffix(rest, "]") {
		o.Value, o.HasValue, rest = rest[at+2:len(rest)-1], true, rest[:at]
	}
	o.Syntax = strings.TrimSpace(rest)
	list := strings.TrimSuffix(strings.TrimPrefix(o.Syntax, "[=("), ")]")
	if !strings.Contains(list, "|") {
		return
	}
	o.Choices = strings.Split(list, "|")
	if _, err := strconv.ParseFloat(o.Choices[0], 64); err == nil {
		end := &o.Choices[len(o.Choices)-1]
		*end = unitEnd.ReplaceAllString(*end, "")
	}
}
