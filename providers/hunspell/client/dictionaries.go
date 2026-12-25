package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Dictionaries is what hunspell -D reports.
type Dictionaries struct {
	SearchPath, Available, Loaded []string
	folders                       []string
}

// Dictionaries lists the search path and the dictionaries on it.
// Without a name, a missing default dictionary is no failure.
func (c Client) Dictionaries(ctx context.Context, call provider.Call, name string) (Dictionaries, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return Dictionaries{}, err
	}
	if name != "" {
		return c.resolve(ctx, call, name)
	}
	found, err := c.list(ctx, call, DefaultDictionary)
	var refusal *SubjectError
	if errors.As(err, &refusal) && refusal.Code == CodeDictionaryNotFound {
		err = nil
	}
	return found, err
}

// list runs -D. The flag -l and an empty stdin keep hunspell from opening its editor.
func (c Client) list(ctx context.Context, call provider.Call, name string) (Dictionaries, error) {
	ended, err := c.exec(ctx, call, name, []string{"-d", name, "-D", "-l"})
	if err != nil {
		return Dictionaries{}, err
	}
	found, err := parseDictionaries(string(ended.Stderr))
	if err != nil {
		return found, err
	}
	return found, mapStderr(name, ended.Exit, ended.Stderr)
}

func parseDictionaries(text string) (Dictionaries, error) {
	found := Dictionaries{SearchPath: []string{}, Available: []string{}, Loaded: []string{}}
	section := ""
	for _, line := range splitLines(text) {
		switch {
		case line == "SEARCH PATH:":
			section = "path"
		case strings.HasPrefix(line, "AVAILABLE DICTIONARIES"):
			section = "available"
		case line == "LOADED DICTIONARY:":
			section = "loaded"
		case strings.HasPrefix(line, "Can't open ") || strings.HasPrefix(line, "error"):
			section = "message"
		case section == "path":
			found.folders = strings.Split(line, ":")
			for _, folder := range found.folders {
				if folder != "" {
					found.SearchPath = append(found.SearchPath, folder)
				}
			}
		case section == "available" && !slices.Contains(found.Available, line):
			found.Available = append(found.Available, line)
		case section == "loaded":
			found.Loaded = append(found.Loaded, line)
		}
	}
	if len(found.folders) == 0 {
		return found, &RuntimeError{Err: fmt.Errorf("no search path in the output of -D")}
	}
	return found, nil
}

// resolve proves that hunspell loads each named dictionary.
// hunspell reports only a missing base dictionary, and silently ignores a missing extension.
func (c Client) resolve(ctx context.Context, call provider.Call, names string) (Dictionaries, error) {
	parts := strings.Split(names, ",")
	if slices.Contains(parts, "") || strings.ContainsAny(names, "\n\x00") {
		return Dictionaries{}, &UsageError{Field: "dictionary", Detail: "empty dictionary name"}
	}
	found, err := c.list(ctx, call, names)
	if err != nil {
		return found, err
	}
	if len(found.Loaded) == 0 {
		return found, &RuntimeError{Err: fmt.Errorf("no loaded dictionary in the output of -D")}
	}
	for _, name := range parts[1:] {
		if !slices.ContainsFunc(found.folders, func(folder string) bool { return holds(folder, name) }) {
			return found, &SubjectError{Code: CodeDictionaryNotFound, Subject: name}
		}
	}
	return found, nil
}

func holds(folder, name string) bool {
	if folder != "" {
		name = folder + "/" + name
	}
	return platform.CheckRegularInput(name+".dic") == nil || platform.CheckRegularInput(name+".dic.hz") == nil
}
