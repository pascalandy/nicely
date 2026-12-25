package client

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

var listArgs = map[string]string{
	"tags": "-list", "writable-tags": "-listw", "groups": "-listg", "deletable-groups": "-listd",
	"supported-extensions": "-listf", "recognized-extensions": "-listr", "writable-extensions": "-listwf",
	"languages": "-lang", "charsets": "-charset",
}

// List returns the names that this ExifTool knows. A group narrows the tags, and a
// family from 0 to 8 chooses the kind of groups.
func (c Client) List(ctx context.Context, call provider.Call, kind, group, family string) ([]string, error) {
	option, known := listArgs[kind]
	switch {
	case !known:
		return nil, usage("kind", kind)
	case group != "" && (!strings.HasSuffix(kind, "tags") || !groupForm.MatchString(group) || strings.EqualFold(group, "progress")):
		return nil, usage("group", group)
	case family != "" && (kind != "groups" || len(family) != 1 || family < "0" || family > "8"):
		return nil, usage("family", family)
	}
	args := []string{option + family}
	if group != "" {
		args = append(args, "-"+group+":All")
	}
	out, err := c.text(ctx, call, kind, args...)
	if err != nil {
		return nil, err
	}
	values, err := parseList(kind, string(out))
	if err == nil && len(values) == 0 {
		err = tagNotFound(group)
	}
	return values, err
}

// parseList reads the first list of an answer: a title that ends with a colon, then
// indented lines of names. A language line holds its code and its name.
func parseList(kind, out string) ([]string, error) {
	title, body, ok := strings.Cut(out, ":\n")
	if !ok || strings.Contains(title, "\n") {
		return nil, runtimeError(kind)
	}
	values := []string{}
	for line := range strings.Lines(body) {
		if !strings.HasPrefix(line, "  ") {
			break
		}
		words := strings.Fields(line)
		switch {
		case strings.TrimSpace(line) == "[empty list]":
			return values, nil
		case kind == "languages" && len(words) > 0:
			values = append(values, words[0])
		default:
			values = append(values, words...)
		}
	}
	if len(values) == 0 {
		return nil, runtimeError(kind)
	}
	return values, nil
}

// Database writes the details of each tag as XML, or the known places as CSV.
func (c Client) Database(ctx context.Context, call provider.Call, kind string, t Target) (Written, error) {
	args, verify := []string{"-listx"}, verifyXML
	switch kind {
	case "tags":
	case "places":
		args, verify = []string{"-q", "-listgeo"}, verifyPlaces
	default:
		return Written{}, usage("kind", kind)
	}
	return c.report(ctx, call, kind, t, nil, given(args), verify)
}

func given(args []string) func() ([]string, error) {
	return func() ([]string, error) { return args, nil }
}

// report streams the stdout of one call into a published file.
func (c Client) report(ctx context.Context, call provider.Call, input string, t Target, inputs []string, args func() ([]string, error), verify func([]byte) error) (Written, error) {
	out, overwrite, err := checkOutput(t, inputs...)
	if err != nil {
		return Written{Output: t.Output, Overwrite: overwrite}, err
	}
	size, err := publish(t, out, input, func(stage string) error {
		words, err := args()
		if err != nil {
			return err
		}
		if err := c.stream(ctx, call, input, stage, words...); err != nil {
			return err
		}
		data, err := os.ReadFile(stage)
		if err != nil {
			return runtimeError(input)
		}
		return verify(data)
	})
	return Written{Output: t.Output, Bytes: size, Overwrite: overwrite}, err
}

func verifyXML(data []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	elements := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) && elements > 0 {
			return nil
		}
		if err != nil {
			return runtimeError("XML")
		}
		if _, ok := token.(xml.StartElement); ok {
			elements++
		}
	}
}

func verifyPlaces(data []byte) error {
	lines := strings.Split(string(data), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "City,Region,") || lines[len(lines)-1] != "" {
		return runtimeError("places")
	}
	for _, line := range lines[1 : len(lines)-1] {
		if strings.Count(line, ",") < strings.Count(lines[0], ",") {
			return runtimeError("places")
		}
	}
	return nil
}
