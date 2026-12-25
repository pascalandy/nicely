package client

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Kinds of the place that a config names for a journal.
const (
	KindFile    = "file"
	KindFolder  = "folder"
	KindMissing = "missing"
)

// Journal is one journal of a config.
type Journal struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Encrypted bool   `json:"encrypted"`
	Kind      string `json:"kind"`

	raw      any
	settings settings
}

// settings holds the config keys that change what jrnl reads or writes.
type settings struct {
	timeFormat, tagSymbols string
	hour, minute           int
}

// readConfig reads the journals of a jrnl config without jrnl, which would write the file again.
func readConfig(path string) ([]Journal, error) {
	if err := checkFile("config", path); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	invalid := &SubjectError{Code: CodeInvalidConfig, Subject: path}
	var top map[string]any
	// jrnl 1 wrote JSON, and jrnl 4 upgrades such a config with a question.
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") || !utf8.Valid(raw) || yaml.Unmarshal(raw, &top) != nil {
		return nil, invalid
	}
	named, ok := top["journals"].(map[string]any)
	if !ok || len(named) == 0 {
		return nil, invalid
	}
	found := make([]Journal, 0, len(named))
	for name, value := range named {
		own := map[string]any{"journal": value}
		if table, ok := value.(map[string]any); ok {
			own = table
		}
		j := Journal{Name: name, raw: value}
		pick := func(key string) any {
			if v, ok := own[key]; ok {
				return v
			}
			return top[key]
		}
		place, isText := pick("journal").(string)
		if !isText || place == "" || strings.ContainsRune(place, 0) {
			return nil, invalid
		}
		j.Path, j.Encrypted, j.Kind = expand(place), truthy(pick("encrypt")), kindOf(expand(place))
		if j.settings, ok = readSettings(pick); !ok {
			return nil, invalid
		}
		found = append(found, j)
	}
	slices.SortFunc(found, func(a, b Journal) int { return strings.Compare(a.Name, b.Name) })
	return found, nil
}

// readSettings applies the defaults of get_default_config in jrnl/config.py.
func readSettings(pick func(string) any) (settings, bool) {
	s := settings{timeFormat: "%F %r", tagSymbols: "#@", hour: 9}
	for key, to := range map[string]*string{"timeformat": &s.timeFormat, "tagsymbols": &s.tagSymbols} {
		if v := pick(key); v != nil {
			text, ok := v.(string)
			if !ok || text == "" {
				return s, false
			}
			*to = text
		}
	}
	for key, to := range map[string]*int{"default_hour": &s.hour, "default_minute": &s.minute} {
		if v := pick(key); v != nil {
			number, ok := v.(int)
			if !ok || number < 0 || number > 59 || (key == "default_hour" && number > 23) {
				return s, false
			}
			*to = number
		}
	}
	return s, true
}

func truthy(v any) bool { return v != nil && v != false && v != "" && v != 0 }

func kindOf(path string) string {
	info, err := os.Stat(path)
	switch {
	case strings.HasSuffix(path, "/") || err == nil && info.IsDir():
		return KindFolder
	case err != nil:
		return KindMissing
	}
	return KindFile
}

var variable = regexp.MustCompile(`\$(?:([A-Za-z0-9_]+)|\{([^}]*)\})`)

// expand replaces variables and a leading ~ as jrnl does. An unknown variable stays.
func expand(path string) string {
	path = variable.ReplaceAllStringFunc(path, func(word string) string {
		match := variable.FindStringSubmatch(word)
		if value, ok := os.LookupEnv(match[1] + match[2]); ok {
			return value
		}
		return word
	})
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/') {
		if home, err := os.UserHomeDir(); err == nil {
			return home + rest
		}
	}
	return path
}

// pick selects one journal and refuses the types that this provider does not read.
func pick(config, name string) (Journal, error) {
	found, err := readConfig(config)
	if err != nil {
		return Journal{}, err
	}
	at := slices.IndexFunc(found, func(j Journal) bool { return j.Name == name })
	if at < 0 {
		return Journal{}, &SubjectError{Code: CodeUnknownJournal, Subject: name}
	}
	if j := found[at]; j.Encrypted || j.Kind == KindFolder {
		return Journal{}, &SubjectError{Code: CodeUnsupportedJournal, Subject: name}
	}
	return found[at], nil
}
