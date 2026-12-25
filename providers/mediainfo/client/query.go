package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Parameter is one field of a stream kind.
type Parameter struct {
	Section    string `json:"section"`
	Name       string `json:"name"`
	Deprecated bool   `json:"deprecated"`
}

// OutputFormat is one output that mediainfo lists.
type OutputFormat struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	MediaType   string `json:"media_type"`
}

const (
	fieldEnd      = "\x1f"
	streamEnd     = "\x1e"
	templateLimit = 64 << 10
)

// Query gives the asked fields of each stream of one kind.
func (c Client) Query(ctx context.Context, call provider.Call, input, section string, fields []string) ([]map[string]string, Media, error) {
	if !slices.Contains(Kinds, section) || len(fields) == 0 {
		return nil, Media{}, invalid("section", "unknown section or no field")
	}
	if err := c.open(ctx, call, input); err != nil {
		return nil, Media{}, err
	}
	known, err := c.Parameters(ctx, call, section)
	if err != nil {
		return nil, Media{}, err
	}
	for _, field := range fields {
		if !slices.ContainsFunc(known, func(p Parameter) bool { return p.Name == field }) {
			return nil, Media{}, invalid("field", "%s has no field %q", section, field)
		}
	}
	m, err := c.inspect(ctx, call, input)
	if err != nil {
		return nil, Media{}, err
	}
	data, _, err := c.capture(ctx, call, input, "--Output="+section+";%"+strings.Join(fields, "%"+fieldEnd+"%")+"%"+streamEnd)
	if err != nil {
		return nil, Media{}, err
	}
	streams, err := parseStreams(string(data), fields)
	return streams, m, err
}

func parseStreams(text string, fields []string) ([]map[string]string, error) {
	text, whole := strings.CutSuffix(text, "\n")
	if !whole {
		return nil, errShape
	}
	streams := []map[string]string{}
	rows := strings.Split(text, streamEnd)
	if rows[len(rows)-1] != "" {
		return nil, errShape
	}
	for _, row := range rows[:len(rows)-1] {
		values := strings.Split(row, fieldEnd)
		if len(values) != len(fields) {
			return nil, errShape
		}
		stream := map[string]string{}
		for i, field := range fields {
			stream[field] = values[i]
		}
		streams = append(streams, stream)
	}
	return streams, nil
}

// Template fills a template file, which the client checks first, because mediainfo ignores a wrong one.
func (c Client) Template(ctx context.Context, call provider.Call, input, template string) (string, Media, error) {
	if err := checkInput(template); err != nil {
		return "", Media{}, invalid("template", "the template is no readable local file")
	}
	if err := c.open(ctx, call, input); err != nil {
		return "", Media{}, err
	}
	text, err := readTemplate(template)
	if err != nil {
		return "", Media{}, err
	}
	known, err := c.Parameters(ctx, call, "")
	if err != nil {
		return "", Media{}, err
	}
	if err := checkTemplate(text, known); err != nil {
		return "", Media{}, err
	}
	m, err := c.inspect(ctx, call, input)
	if err != nil {
		return "", Media{}, err
	}
	dir, err := os.MkdirTemp("", "ncly-mediainfo-")
	if err != nil {
		return "", Media{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	private := filepath.Join(dir, "template")
	if err := os.WriteFile(private, []byte(text), 0o600); err != nil {
		return "", Media{}, err
	}
	data, _, err := c.capture(ctx, call, input, "--Output=file://"+private)
	if err != nil {
		return "", Media{}, err
	}
	result, whole := strings.CutSuffix(string(data), "\n")
	if !whole {
		return "", Media{}, errShape
	}
	return result, m, nil
}

func readTemplate(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, templateLimit+1))
	if err != nil {
		return "", err
	}
	if len(data) > templateLimit || !utf8.Valid(data) {
		return "", invalid("template", "the template is over 64 KiB or is not UTF-8")
	}
	// mediainfo ignores a template that starts with a byte order mark, and it also ends a line at a lone carriage return.
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(string(data), "\ufeff")), nil
}

var (
	templateLine  = regexp.MustCompile(`^(?:(General|Video|Audio|Text|Other|Image|Menu)(?:_Begin|_Middle|_End)?|(?:Page|File)_(?:Begin|Middle|End));(.*)$`)
	templateField = regexp.MustCompile(`%([^%\s]+)%`)
)

func checkTemplate(text string, known []Parameter) error {
	texts := 0
	for i, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		m := templateLine.FindStringSubmatch(line)
		// mediainfo can print the file that such a text names, and it drops each quote first.
		if m == nil || strings.Contains(strings.ReplaceAll(m[2], `"`, ""), "file://") {
			return invalid("template", "line %d is no section with a text", i+1)
		}
		if slices.Contains(Kinds, strings.TrimSuffix(line, ";"+m[2])) && m[2] != "" {
			texts++
		}
		for _, field := range templateField.FindAllStringSubmatch(m[2], -1) {
			if !slices.ContainsFunc(known, func(p Parameter) bool { return p.Name == field[1] && (m[1] == "" || p.Section == m[1]) }) {
				return invalid("field", "line %d names the unknown field %q", i+1, field[1])
			}
		}
	}
	// mediainfo prints its plain report when no stream section has a text.
	if texts == 0 {
		return invalid("template", "the template is empty")
	}
	return nil
}

var parameterLine = regexp.MustCompile(`^(\S+)\s*(: Deprecated)?\s*$`)

// Parameters lists the fields of one stream kind, or of each one.
func (c Client) Parameters(ctx context.Context, call provider.Call, section string) ([]Parameter, error) {
	ended, problem := wrap.Exec(ctx, call, c.program("", "--Info-Parameters"))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	if err := mapExit(ended); err != nil {
		return nil, err
	}
	all, err := parseParameters(string(ended.Stdout))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(p Parameter) bool { return section != "" && p.Section != section }), nil
}

// parseParameters reads one block for each stream kind, whose first line is the kind.
func parseParameters(text string) ([]Parameter, error) {
	var list []Parameter
	current, seen := "", 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			current = ""
			continue
		}
		m := parameterLine.FindStringSubmatch(line)
		if m == nil {
			return nil, errShape
		}
		if current == "" {
			if seen == len(Kinds) || m[1] != Kinds[seen] {
				return nil, errShape
			}
			current = m[1]
			seen++
			continue
		}
		list = append(list, Parameter{current, m[1], m[2] != ""})
	}
	if seen != len(Kinds) {
		return nil, errShape
	}
	return list, nil
}

var formatLine = regexp.MustCompile(`^(\S+)\s+: (.+) ([a-z]+/[a-z+]+)$`)

// OutputFormats lists the outputs that mediainfo names. It exits 1 after the whole list.
func (c Client) OutputFormats(ctx context.Context, call provider.Call) ([]OutputFormat, error) {
	ended, problem := wrap.Exec(ctx, call, c.program("", "--Info_OutputFormats"))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	if ended.Exit > 1 {
		return nil, mapExit(ended)
	}
	return parseFormats(string(ended.Stdout))
}

func parseFormats(text string) ([]OutputFormat, error) {
	text, whole := strings.CutSuffix(text, "\n")
	if !whole {
		return nil, errShape
	}
	var list []OutputFormat
	for _, line := range strings.Split(text, "\n") {
		m := formatLine.FindStringSubmatch(line)
		if m == nil {
			return nil, errShape
		}
		list = append(list, OutputFormat{m[1], m[2], m[3]})
	}
	return list, nil
}
