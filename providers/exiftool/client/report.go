package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

type format struct {
	args   []string
	verify func([]byte) error
}

// endsWith refuses a report that stops before its last mark.
func endsWith(mark string) func([]byte) error {
	return func(data []byte) error {
		if !bytes.HasSuffix(bytes.TrimSpace(data), []byte(mark)) {
			return runtimeError("report")
		}
		return nil
	}
}

func verifyJSON(data []byte) error {
	if !json.Valid(data) {
		return runtimeError("JSON")
	}
	return nil
}

func verifyCSV(data []byte) error {
	if rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll(); err != nil || len(rows) < 2 {
		return runtimeError("CSV")
	}
	return nil
}

var formats = map[string]format{
	"csv": {[]string{"-csv", "-G1"}, verifyCSV}, "json": {[]string{"-j", "-G1"}, verifyJSON},
	"xml": {[]string{"-X"}, verifyXML}, "html": {[]string{"-h", "-G1"}, endsWith("</table>")},
	"php": {[]string{"-php", "-G1"}, endsWith(");")}, "args": {[]string{"-args", "-G1"}, endsWith("")},
	"tab": {[]string{"-t", "-s", "-G1"}, endsWith("")}, "text": {[]string{"-s", "-G1"}, endsWith("")},
}

// Export writes the metadata of files as one report.
func (c Client) Export(ctx context.Context, call provider.Call, name string, q Query, t Target) (Written, error) {
	f, ok := formats[name]
	if !ok {
		return Written{}, usage("format", name)
	}
	return c.query(ctx, call, q, t, f)
}

// Plot draws the numbers of the chosen tags as one SVG chart.
func (c Client) Plot(ctx context.Context, call provider.Call, q Query, t Target) (Written, error) {
	return c.query(ctx, call, q, t, format{[]string{"-plot"}, endsWith("</svg>")})
}

func (c Client) query(ctx context.Context, call provider.Call, q Query, t Target, f format) (Written, error) {
	args, err := q.args(f.args...)
	if err != nil {
		return Written{}, err
	}
	if err := q.check(); err != nil {
		return Written{}, err
	}
	return c.report(ctx, call, q.name(), t, q.Inputs, given(args), f.verify)
}

// Dump writes the structure of the metadata of one file, as a web page or as text.
func (c Client) Dump(ctx context.Context, call provider.Call, input, name string, t Target) (Written, error) {
	f := format{[]string{"-htmlDump"}, func(data []byte) error {
		if bytes.Contains(data, []byte("No EXIF or TIFF information found")) {
			return tagNotFound("EXIF")
		}
		return endsWith("</html>")(data)
	}}
	switch name {
	case "html":
	case "text":
		f = format{[]string{"-v3"}, endsWith("")}
	default:
		return Written{}, usage("format", name)
	}
	return c.query(ctx, call, Query{Inputs: []string{input}}, t, f)
}

// Extract writes the raw bytes of one tag, such as an embedded preview image.
func (c Client) Extract(ctx context.Context, call provider.Call, input, tag string, t Target) (Written, error) {
	arg, err := readArg(tag)
	if err != nil || strings.ContainsAny(tag, "*?") || strings.HasSuffix(strings.ToLower(tag), ":all") || strings.EqualFold(tag, "all") {
		return Written{}, tagInvalid(tag)
	}
	if err := checkInput(input); err != nil {
		return Written{}, err
	}
	find := func() ([]string, error) { return c.oneTag(ctx, call, input, tag, arg) }
	return c.report(ctx, call, input, t, []string{input}, find, func([]byte) error { return nil })
}

// oneTag gives the call that prints one tag. ExifTool joins the values of one name in several
// groups, so this finds the only group first.
func (c Client) oneTag(ctx context.Context, call provider.Call, input, tag, arg string) ([]string, error) {
	files, err := c.records(ctx, call, input, []string{"-j", "-G1", arg, "-ExifTool:Error", "--", platform.FileArg(input)})
	switch {
	case err != nil:
		return nil, err
	case len(files) != 1:
		return nil, runtimeError(input)
	case len(files[0].Tags) == 0:
		return nil, tagNotFound(tag)
	case len(files[0].Tags) > 1:
		return nil, &Error{Code: CodeTagInvalid, Reason: "tag_ambiguous", Value: tag}
	}
	for key := range files[0].Tags {
		arg = "-" + key
	}
	if strings.HasSuffix(tag, "#") {
		arg = strings.TrimSuffix(arg, "#") + "#"
	}
	return []string{"-b", arg, "--", platform.FileArg(input)}, nil
}
