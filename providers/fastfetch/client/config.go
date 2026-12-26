package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Program is a command that a config runs, in a module or as the source of a logo.
type Program struct {
	Kind    string `json:"kind"`
	Command string `json:"command"`
	// Shell and Param replace /bin/sh -c in front of the command.
	Shell string `json:"shell,omitempty"`
	Param string `json:"param,omitempty"`
}

// Line is the whole command, as fastfetch starts it.
func (p Program) Line() string {
	return strings.Join(slices.DeleteFunc([]string{p.Shell, p.Param, p.Command}, func(part string) bool { return part == "" }), " ")
}

const (
	typeCommand    = "command"
	typeCommandRaw = "command-raw"
)

// networkModules send a request to a server, so no command runs them.
var networkModules = []string{"publicip", "weather"}

func isNetwork(name string) bool {
	return slices.ContainsFunc(networkModules, func(n string) bool { return strings.EqualFold(n, name) })
}

func networkError(name string) error {
	return &Error{Code: CodeNetworkBlocked, Reason: "network_blocked", Value: name}
}

func configError(reason string) error { return &Error{Code: CodeConfigInvalid, Reason: reason} }

// checkConfig returns the config as one object, and the programs that it runs. It refuses what two JSON readers can read in two ways:
// equal keys, and a NUL, where fastfetch ends a string.
func checkConfig(data []byte) (map[string]any, []Program, error) {
	if !utf8.Valid(data) {
		return nil, nil, configError("config_syntax")
	}
	clean, ok := stripComments(bytes.TrimPrefix(data, []byte("\uFEFF")))
	if !ok {
		return nil, nil, configError("config_syntax")
	}
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.UseNumber()
	root, err := readValue(dec)
	if err != nil {
		var typed *Error
		if errors.As(err, &typed) {
			return nil, nil, err
		}
		return nil, nil, configError("config_syntax")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, configError("config_syntax")
	}
	object, isObject := root.(map[string]any)
	if !isObject {
		return nil, nil, configError("config_syntax")
	}
	programs := []Program{}
	if err := inspect(root, &programs); err != nil {
		return nil, nil, err
	}
	return object, programs, nil
}

// readValue reads one JSON value, and refuses equal keys and NUL characters.
func readValue(dec *json.Decoder) (any, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := token.(type) {
	case string:
		if strings.Contains(v, "\x00") {
			return nil, configError("config_ambiguous")
		}
	case json.Delim:
		if v == '[' {
			list := []any{}
			for dec.More() {
				item, err := readValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, item)
			}
			_, err := dec.Token()
			return list, err
		}
		object := map[string]any{}
		for dec.More() {
			key, err := readValue(dec)
			if err != nil {
				return nil, err
			}
			name, _ := key.(string)
			if _, twice := object[name]; twice {
				return nil, configError("config_ambiguous")
			}
			if object[name], err = readValue(dec); err != nil {
				return nil, err
			}
		}
		_, err := dec.Token()
		return object, err
	}
	return token, nil
}

// inspect looks at each type and each name in a list, wherever it stands, so an
// unusual config is refused rather than missed.
func inspect(value any, programs *[]Program) error {
	switch v := value.(type) {
	case string:
		// A Lua format can load another file with dofile, so it counts as a program.
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "lua:") {
			*programs = append(*programs, Program{Kind: "lua", Command: v})
		}
	case []any:
		for _, item := range v {
			if name, isText := item.(string); isText {
				if err := classify(name, nil, programs); err != nil {
					return err
				}
			}
			if err := inspect(item, programs); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, key := range slices.Sorted(mapKeys(v)) {
			if name, isText := v[key].(string); isText && strings.EqualFold(key, "type") {
				if err := classify(name, v, programs); err != nil {
					return err
				}
			}
			if err := inspect(v[key], programs); err != nil {
				return err
			}
		}
	}
	return nil
}

func mapKeys(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range m {
			if !yield(key) {
				return
			}
		}
	}
}

// word shows a value of a config, also one that is no text.
func word(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	}
	return fmt.Sprint(value)
}

func classify(name string, object map[string]any, programs *[]Program) error {
	switch {
	case isNetwork(name):
		return networkError(name)
	case strings.EqualFold(name, typeCommand):
		*programs = append(*programs, Program{Kind: "module", Command: word(object["text"]), Shell: word(object["shell"]), Param: word(object["param"])})
	case strings.EqualFold(name, typeCommandRaw):
		*programs = append(*programs, Program{Kind: "logo", Command: word(object["source"])})
	case strings.EqualFold(name, "kitty-icat"):
		return &Error{Code: CodeLogoInvalid, Reason: "config_image", Value: name}
	}
	return nil
}

// stripComments replaces each comment and each trailing comma with spaces.
func stripComments(data []byte) ([]byte, bool) {
	out := slices.Clone(data)
	comma := -1
	for i := 0; i < len(out); {
		b := out[i]
		switch b {
		case '"':
			end := stringEnd(out, i)
			if end < 0 {
				return nil, false
			}
			comma, i = -1, end
		case '/':
			end := commentEnd(out, i)
			if end < 0 {
				return nil, false
			}
			for ; i < end; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
		case ' ', '\t', '\r', '\n':
			i++
		default:
			if (b == ']' || b == '}') && comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
			if b == ',' {
				comma = i
			}
			i++
		}
	}
	return out, true
}

// stringEnd returns the index after the string that starts at i, or -1.
func stringEnd(data []byte, i int) int {
	for i++; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return -1
}

// commentEnd returns the index after the comment that starts at i, or -1.
func commentEnd(data []byte, i int) int {
	rest := data[i:]
	if bytes.HasPrefix(rest, []byte("//")) {
		if n := bytes.IndexByte(rest, '\n'); n >= 0 {
			return i + n
		}
		return len(data)
	}
	if bytes.HasPrefix(rest, []byte("/*")) {
		if n := bytes.Index(rest[2:], []byte("*/")); n >= 0 {
			return i + n + 4
		}
	}
	return -1
}
