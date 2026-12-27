package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Query selects files and tags. Without tags, it selects every tag.
type Query struct {
	Inputs     []string
	Tags       []string
	DateFormat string
	Extensions []string
	Numeric    bool
	Embedded   bool
	Recurse    bool
}

// File holds the metadata of one file. Each key is a group and a tag, such as IFD0:Artist.
type File struct {
	Path string
	Tags map[string]any
}

func (q Query) check() error {
	if len(q.Extensions) > 0 && !q.Recurse {
		return usage("extension", q.Extensions[0])
	}
	for _, ext := range q.Extensions {
		if !plainExtension.MatchString("." + ext) {
			return usage("extension", ext)
		}
	}
	for _, input := range q.Inputs {
		if info, err := os.Stat(input); err == nil && info.IsDir() && q.Recurse {
			dir, err := os.Open(input)
			if err != nil {
				return mapInput(input, err)
			}
			_ = dir.Close()
			continue
		}
		if err := checkInput(input); err != nil {
			return err
		}
	}
	return nil
}

// args builds a call that reads. Each path follows "--", so none becomes an option.
func (q Query) args(format ...string) ([]string, error) {
	tags, err := readArgs(q.Tags)
	if err != nil {
		return nil, err
	}
	args := append([]string{}, format...)
	if q.Numeric {
		args = append(args, "-n")
	}
	if q.Embedded {
		args = append(args, "-ee")
	}
	if q.DateFormat != "" {
		args = append(args, "-d", q.DateFormat)
	}
	if q.Recurse {
		args = append(args, "-r")
	}
	for _, ext := range q.Extensions {
		args = append(args, "-ext", ext)
	}
	args = append(append(args, tags...), "--")
	for _, input := range q.Inputs {
		args = append(args, platform.FileArg(input))
	}
	return args, nil
}

// name returns the input that an error names.
func (q Query) name() string { return strings.Join(q.Inputs, ", ") }

// Read returns the metadata of each file.
func (c Client) Read(ctx context.Context, call provider.Call, q Query) ([]File, error) {
	args, err := q.args("-j", "-G1")
	if err != nil {
		return nil, err
	}
	if err := q.check(); err != nil {
		return nil, err
	}
	files, err := c.records(ctx, call, q.name(), args)
	if err == nil && !q.Recurse && len(q.Inputs) > 0 && len(files) == 0 {
		return nil, runtimeError(q.name())
	}
	return files, err
}

// records decodes one JSON answer. ExifTool puts the error of a file in its record.
func (c Client) records(ctx context.Context, call provider.Call, input string, args []string) ([]File, error) {
	ended, err := c.exec(ctx, call, input, args...)
	if err != nil {
		return nil, err
	}
	var records []map[string]any
	decoder := json.NewDecoder(bytes.NewReader(ended.Stdout))
	decoder.UseNumber()
	if err := decoder.Decode(&records); err != nil && (err != io.EOF || ended.Exit == 0 && len(bytes.TrimSpace(ended.Stdout)) > 0) {
		return nil, runtimeError(input)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, runtimeError(input)
	}
	files := []File{}
	for _, record := range records {
		path, ok := record["SourceFile"].(string)
		if !ok {
			return nil, runtimeError(input)
		}
		delete(record, "SourceFile")
		if message, failed := record["ExifTool:Error"].(string); failed {
			if err := matchMessage(message, path); err != nil {
				return nil, err
			}
			return nil, runtimeError(path)
		}
		files = append(files, File{Path: path, Tags: record})
	}
	if ended.Exit != 0 {
		return nil, mapFailure(input, ended.Stderr)
	}
	return files, nil
}

// Format fills a template with the tags of each file, one line per line of the template.
func (c Client) Format(ctx context.Context, call provider.Call, template string, q Query) ([]string, error) {
	if strings.TrimSpace(template) == "" || strings.ContainsRune(template, 0) || braceCode.MatchString(template) {
		return nil, usage("template", template)
	}
	if err := q.check(); err != nil {
		return nil, err
	}
	// A final newline keeps the template from naming a file that holds another template.
	args, err := q.args("-p-", template+"\n")
	if err != nil {
		return nil, err
	}
	out, err := c.text(ctx, call, q.name(), args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, tagNotFound(template)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"), nil
}

// Difference is one tag whose value differs. A missing side is nil.
type Difference struct {
	Group, Tag  string
	Left, Right *string
}

var differenceForm = regexp.MustCompile(`^([<>]) (?:\[([^\]]+)\] +(\S+)|) *: (.*)$`)

// Compare lists the tags that differ between two files. Without tags, it leaves out
// the group System, which holds the name and the dates of each file.
func (c Client) Compare(ctx context.Context, call provider.Call, left, right string, tags []string) ([]Difference, error) {
	args, err := readArgs(tags)
	if err != nil {
		return nil, err
	}
	for _, path := range []string{left, right} {
		if err := checkInput(path); err != nil {
			return nil, err
		}
	}
	if err := platform.CheckDistinctPaths(left, right); err != nil {
		return nil, usage("same_file", right)
	}
	s, done, err := newScratch()
	if err != nil {
		return nil, err
	}
	defer done()
	leftLink, err := s.link("left"+extension(left), left)
	if err != nil {
		return nil, err
	}
	rightLink, err := s.link("right"+extension(right), right)
	if err != nil {
		return nil, err
	}
	// ExifTool reports a damaged file here as one more difference, so read both first.
	if _, err := c.records(ctx, call, left, []string{"-j", "-G1", "-Error", "-FileType", "--", platform.FileArg(left), platform.FileArg(right)}); err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		args = []string{"--System:All"}
	}
	args = append(append([]string{"-s"}, args...), "-diff", rightLink, "--", leftLink)
	out, err := c.text(ctx, call, left, args...)
	if err != nil {
		return nil, err
	}
	return parseDifferences(left, string(out))
}

// parseDifferences reads "< [Group] Tag : value" and "> ...". The second side of one tag has no name.
func parseDifferences(input, out string) ([]Difference, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !strings.HasPrefix(lines[0], "======== diff < ") {
		return nil, runtimeError(input)
	}
	found := []Difference{}
	for _, line := range lines[1:] {
		if line == "(no metadata differences)" && len(lines) == 2 {
			return found, nil
		}
		m := differenceForm.FindStringSubmatch(line)
		if m == nil {
			return nil, runtimeError(input)
		}
		if m[2] != "" {
			found = append(found, Difference{Group: m[2], Tag: m[3]})
		}
		if len(found) == 0 {
			return nil, runtimeError(input)
		}
		last := &found[len(found)-1]
		if m[1] == "<" {
			last.Left = &m[4]
		} else {
			last.Right = &m[4]
		}
	}
	if len(found) == 0 {
		return nil, runtimeError(input)
	}
	return found, nil
}
