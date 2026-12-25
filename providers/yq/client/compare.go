package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"
)

// version is a line that yq keeps, and the YAML reader of Go refuses the version that it names.
var version = regexp.MustCompile(`(?m)^%YAML 1\.[0-9]+[ \t\r]*(?:#.*)?\n`)

func parseYAML(data []byte) ([]*yaml.Node, error) {
	var nodes []*yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(version.ReplaceAll(data, nil)))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nodes, nil
		}
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, doc.Content[0])
	}
}

func parseJSON(data []byte) ([]*yaml.Node, error) {
	var nodes []*yaml.Node
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	for {
		var value any
		err := dec.Decode(&value)
		if errors.Is(err, io.EOF) {
			return nodes, nil
		}
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, nodeOf(value))
	}
}

// nodeOf gives a decoded JSON or TOML value the shape of a YAML node.
func nodeOf(value any) *yaml.Node {
	scalar := func(tag, text string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: text} }
	switch v := value.(type) {
	case map[string]any:
		node := &yaml.Node{Kind: yaml.MappingNode}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			node.Content = append(node.Content, scalar("!!str", key), nodeOf(v[key]))
		}
		return node
	case []map[string]any:
		node := &yaml.Node{Kind: yaml.SequenceNode}
		for _, item := range v {
			node.Content = append(node.Content, nodeOf(item))
		}
		return node
	case []any:
		node := &yaml.Node{Kind: yaml.SequenceNode}
		for _, item := range v {
			node.Content = append(node.Content, nodeOf(item))
		}
		return node
	case nil:
		return scalar("!!null", "null")
	case string:
		return scalar("!!str", v)
	case time.Time:
		return scalar("!!timestamp", v.Format("2006-01-02T15:04:05.999999999"))
	case json.Number:
		return scalar("!!float", v.String())
	default:
		return scalar("!!float", fmt.Sprint(v))
	}
}

// roots gives the kinds of result that a format can hold. yq writes another kind as plain text, with exit 0.
var roots = map[string][]yaml.Kind{
	"toml": {yaml.MappingNode}, "hcl": {yaml.MappingNode}, "ini": {yaml.MappingNode}, "xml": {yaml.MappingNode},
	"props": {yaml.MappingNode, yaml.SequenceNode}, "csv": {yaml.SequenceNode}, "tsv": {yaml.SequenceNode},
}

// admit refuses the results that yq would write as a damaged file.
func admit(to string, want []*yaml.Node) error {
	if len(want) == 0 {
		return &EmptyOutputError{}
	}
	if !streams[to] && len(want) > 1 {
		return &UnsupportedOutputError{Detail: fmt.Sprintf("%s holds one result, and the expression gave %d", to, len(want))}
	}
	if kinds := roots[to]; kinds != nil && !slices.Contains(kinds, want[0].Kind) {
		return &UnsupportedOutputError{Detail: "the result has a shape that " + to + " cannot hold"}
	}
	return nil
}

// verify reads an output again and compares it with the results. It refuses a damaged output.
// Its first result is false when the output lost a value, such as a nested map in INI.
func (s *session) verify(data []byte, want []*yaml.Node) (bool, error) {
	var got []*yaml.Node
	var err error
	switch s.to {
	case "yaml", "kyaml":
		got, err = parseYAML(data)
	case "json":
		got, err = parseJSON(data)
	case "shell":
		if len(data) == 0 {
			return false, &EmptyOutputError{}
		}
		if !shellWhole(data) {
			return false, drift("yq gave damaged shell")
		}
		return shellHolds(data, want[0]), nil
	case "toml":
		var table map[string]any
		if _, err := toml.Decode(string(data), &table); err != nil {
			return false, &UnsupportedOutputError{Detail: "yq gives invalid TOML for this result"}
		}
		got = []*yaml.Node{nodeOf(table)}
	default:
		if got, err = s.readAgain(data); err != nil {
			return false, err
		}
	}
	if err != nil || len(got) != len(want) || !bytes.HasSuffix(data, []byte("\n")) && streams[s.to] {
		return false, drift("yq gave damaged %s", s.to)
	}
	complete := true
	for i := range want {
		complete = complete && holds(want[i], got[i], s.to == "xml")
	}
	if !complete && s.to == "yaml" {
		return false, drift("the YAML output differs from the results")
	}
	return complete, nil
}

// readAgain lets yq read an output that Go has no reader for.
func (s *session) readAgain(data []byte) ([]*yaml.Node, error) {
	if s.to == "xml" {
		if n, err := xmlRoots(data); err != nil || n != 1 {
			return nil, &UnsupportedOutputError{Detail: "XML needs one root element with valid names"}
		}
	}
	path := filepath.Join(s.dir, "again")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, &RuntimeError{Err: err}
	}
	if err := s.keepsMaps(path); err != nil {
		return nil, err
	}
	reader := *s
	reader.verb = "eval"
	got, err := reader.nodes("explode(.)", []string{path}, append([]string{"-p=" + s.to, "-o=yaml"}, s.options...)...)
	var invalid *InvalidInputError
	if errors.As(err, &invalid) {
		return nil, &UnsupportedOutputError{Detail: "yq gives invalid " + s.to + " for this result"}
	}
	return got, err
}

var assignment = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)=`)

// assignments is the whole text that yq writes for shell: one name and one value per line. Quotes hold any other character.
var assignments = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*=(?:'[^']*'|"'"|[^\s'"$` + "`" + `\\;&|<>()])*\n)+$`)

func shellWhole(data []byte) bool { return assignments.Match(data) }

// shellHolds compares the number of variables with the number of values, because yq reads no shell file.
// Two values with one name, such as a_b and a.b, count once.
func shellHolds(data []byte, want *yaml.Node) bool {
	names := map[string]bool{}
	for _, found := range assignment.FindAllSubmatch(data, -1) {
		names[string(found[1])] = true
	}
	return len(names) == leaves(want)
}

func leaves(node *yaml.Node) int {
	if node.Kind == yaml.ScalarNode {
		return 1
	}
	count := 0
	for i, child := range node.Content {
		if node.Kind == yaml.SequenceNode || i%2 == 1 {
			count += leaves(child)
		}
	}
	return max(count, 1)
}

// holds reports whether got has every key and value of want. Several formats hold only text, so types do not count.
// XML has no list of one item, so single accepts the item alone.
func holds(want, got *yaml.Node, single bool) bool {
	switch {
	case single && want.Kind == yaml.SequenceNode && got.Kind != yaml.SequenceNode && len(want.Content) == 1:
		return holds(want.Content[0], got, single)
	case want.Kind != got.Kind || len(want.Content) != len(got.Content):
		return false
	case want.Kind == yaml.ScalarNode:
		return sameText(want, got)
	case want.Kind == yaml.AliasNode:
		return want.Value == got.Value
	case want.Kind == yaml.SequenceNode:
		for i := range want.Content {
			if !holds(want.Content[i], got.Content[i], single) {
				return false
			}
		}
		return true
	}
	values := map[string]*yaml.Node{}
	for i := 0; i+1 < len(got.Content); i += 2 {
		values[key(got.Content[i])] = got.Content[i+1]
	}
	for i := 0; i+1 < len(want.Content); i += 2 {
		value := values[key(want.Content[i])]
		if value == nil || !holds(want.Content[i+1], value, single) {
			return false
		}
	}
	return true
}

func key(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode {
		return node.Value
	}
	text, _ := yaml.Marshal(node)
	return string(text)
}

func sameText(want, got *yaml.Node) bool {
	if want.Value == got.Value {
		return true
	}
	switch want.ShortTag() {
	case "!!null":
		return got.ShortTag() == "!!null" || got.Value == "" || got.Value == "null"
	case "!!bool":
		return strings.EqualFold(want.Value, got.Value)
	case "!!int", "!!float":
		var a, b float64
		return want.Decode(&a) == nil && (&yaml.Node{Kind: yaml.ScalarNode, Value: got.Value}).Decode(&b) == nil && a == b
	case "!!timestamp":
		var a time.Time
		return want.Decode(&a) == nil && a.Format("2006-01-02T15:04:05.999999999") == got.Value
	}
	return false
}
