package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"
)

// structured checks the names of an input. In a text with a front matter, only that part is YAML.
func structured(path string, data []byte, req Request, format string) error {
	switch format {
	case "yaml", "kyaml":
		if req.front {
			offset, err := frontMatter(path, data)
			if err != nil {
				return err
			}
			data = data[:offset]
		}
		return twice(path, repeatedKey(data))
	case "json":
		return twice(path, repeatedJSON(data))
	case "ini", "props":
		return twice(path, repeatedLine(string(data), format == "ini"))
	case "toml":
		var repeated toml.ParseError
		if _, err := toml.Decode(string(data), &map[string]any{}); errors.As(err, &repeated) && strings.Contains(repeated.Message, "already been defined") {
			return &InvalidInputError{Path: path, Detail: repeated.Message}
		}
	case "csv", "tsv":
		return oneName(path, data, format, req.Options.CSVSeparator)
	}
	return nil
}

// repeatedKey returns the first key that one map holds twice, because yq keeps only its last value in JSON.
// Text that this reader refuses gives no key, and yq then reads or refuses it.
func repeatedKey(data []byte) string {
	nodes, _ := parseYAML(data)
	for _, node := range nodes {
		if name := repeatedIn(node); name != "" {
			return name
		}
	}
	return ""
}

func repeatedIn(node *yaml.Node) string {
	seen := map[string]bool{}
	for i, child := range node.Content {
		if node.Kind == yaml.MappingNode && i%2 == 0 {
			name := child.ShortTag() + key(child)
			if seen[name] {
				return key(child)
			}
			seen[name] = true
		}
		if name := repeatedIn(child); name != "" {
			return name
		}
	}
	return ""
}

// oneName refuses a header with one name twice, because yq keeps only the last of these columns.
func oneName(path string, data []byte, format, separator string) error {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	r.LazyQuotes = true
	if format == "tsv" {
		r.Comma = '\t'
	} else if separator != "" {
		r.Comma, _ = utf8.DecodeRuneInString(separator)
	}
	header, _ := r.Read()
	for i, name := range header {
		if slices.Contains(header[:i], name) {
			return &InvalidInputError{Path: path, Detail: "two columns have the name " + name}
		}
	}
	return nil
}

func twice(path, name string) error {
	if name == "" {
		return nil
	}
	return &InvalidInputError{Path: path, Detail: "the key " + name + " stands twice in one map or section"}
}

// repeatedJSON reads every value of a JSON or JSON lines file.
func repeatedJSON(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	// Each open map has its keys, and each open list has nil. In a map, a key and a value take turns.
	var open []map[string]bool
	key := false
	for {
		token, err := dec.Token()
		if err != nil {
			return ""
		}
		switch t := token.(type) {
		case json.Delim:
			switch t {
			case '{':
				open, key = append(open, map[string]bool{}), true
				continue
			case '[':
				open, key = append(open, nil), false
				continue
			}
			open = open[:len(open)-1]
		case string:
			if key {
				if keys := open[len(open)-1]; keys[t] {
					return t
				} else {
					keys[t] = true
				}
				key = false
				continue
			}
		}
		key = len(open) > 0 && open[len(open)-1] != nil
	}
}

// repeatedLine reads the keys of INI and properties files. yq keeps only the last line of a repeated key.
func repeatedLine(text string, sections bool) string {
	seen, section, continued := map[string]bool{}, "", false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		inside := continued
		continued = strings.HasSuffix(line, `\`) && !strings.HasSuffix(line, `\\`)
		if inside || line == "" || strings.ContainsRune("#;!", rune(line[0])) {
			continue
		}
		if sections && line[0] == '[' {
			section = line
			continue
		}
		marks := "=:"
		if !sections {
			marks = "=: \t"
		}
		name := line
		for i := 0; i < len(line); i++ {
			if line[i] == '\\' {
				i++
			} else if strings.IndexByte(marks, line[i]) >= 0 {
				name = strings.TrimSpace(line[:i])
				break
			}
		}
		if seen[section+"\n"+name] {
			return name
		}
		seen[section+"\n"+name] = true
	}
	return ""
}
