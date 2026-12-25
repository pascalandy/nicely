package client

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Module is one kind of fact that fastfetch knows.
type Module struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Kind is fact, drawing, program, or network.
	Kind string `json:"kind"`
}

// Kinds of a module. Only a fact has a JSON form.
const (
	KindFact    = "fact"
	KindDrawing = "drawing"
	KindProgram = "program"
	KindNetwork = "network"
)

// drawings only decorate a text report.
var drawings = []string{"break", "separator", "colors"}

func isDrawing(name string) bool { return slices.Contains(drawings, strings.ToLower(name)) }

// lines runs one list operation, and returns its lines. No list is empty.
func (c Client) lines(ctx context.Context, args ...string) ([]string, error) {
	out, err := c.run(ctx, noConfig, append(args, "--pipe", "true")...)
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(out), "\n")
	if text == "" {
		return nil, runtimeError()
	}
	return strings.Split(text, "\n"), nil
}

// Modules lists each module of fastfetch.
func (c Client) Modules(ctx context.Context) ([]Module, error) {
	lines, err := c.lines(ctx, "--list-modules", "autocompletion")
	if err != nil {
		return nil, err
	}
	modules := make([]Module, 0, len(lines))
	for _, line := range lines {
		name, description, found := strings.Cut(line, ":")
		if !found || name == "" {
			return nil, runtimeError()
		}
		kind := KindFact
		switch {
		case isNetwork(name):
			kind = KindNetwork
		case isDrawing(name):
			kind = KindDrawing
		case strings.EqualFold(name, typeCommand):
			kind = KindProgram
		}
		modules = append(modules, Module{name, description, kind})
	}
	return modules, nil
}

// names checks module names of the caller, and returns them in lowercase.
func (c Client) names(ctx context.Context, given []string) ([]string, error) {
	modules, err := c.Modules(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(given))
	for _, name := range given {
		at := slices.IndexFunc(modules, func(m Module) bool { return strings.EqualFold(m.Name, name) })
		switch {
		case at < 0:
			return nil, &Error{Code: CodeModuleInvalid, Reason: "unknown_module", Value: name}
		case modules[at].Kind == KindNetwork:
			return nil, networkError(name)
		case modules[at].Kind == KindProgram:
			return nil, &Error{Code: CodeModuleInvalid, Reason: "program_module", Value: name}
		}
		names = append(names, strings.ToLower(modules[at].Name))
	}
	return names, nil
}

// LogoName is a built-in logo and its other names.
type LogoName struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

func (l LogoName) matches(name string) bool {
	same := func(other string) bool { return strings.EqualFold(other, name) }
	return same(l.Name) || slices.ContainsFunc(l.Aliases, same)
}

var (
	logoLine = regexp.MustCompile(`^\d+\) +("[^"]+" *)+$`)
	logoName = regexp.MustCompile(`"([^"]+)"`)
)

// Logos lists the built-in logos. The files of the user follow them in the list of fastfetch.
func (c Client) Logos(ctx context.Context) ([]LogoName, error) {
	lines, err := c.lines(ctx, "--list-logos")
	if err != nil {
		return nil, err
	}
	logos := []LogoName{}
	if lines[0] != "Builtin logos:" {
		return nil, runtimeError()
	}
	for _, line := range lines[1:] {
		if line == "" {
			break
		}
		if !logoLine.MatchString(line) {
			return nil, runtimeError()
		}
		logo := LogoName{Aliases: []string{}}
		for i, match := range logoName.FindAllStringSubmatch(line, -1) {
			if i == 0 {
				logo.Name = match[1]
			} else if !slices.Contains(logo.Aliases, match[1]) && match[1] != logo.Name {
				logo.Aliases = append(logo.Aliases, match[1])
			}
		}
		logos = append(logos, logo)
	}
	if len(logos) == 0 {
		return nil, runtimeError()
	}
	return logos, nil
}

// Art is a built-in logo as text.
type Art struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Arts returns the logos with these names, or every logo without a name.
func (c Client) Arts(ctx context.Context, names []string) ([]Art, error) {
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	logos, err := c.Logos(ctx)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if !slices.ContainsFunc(logos, func(l LogoName) bool { return l.matches(name) }) {
			return nil, unknownLogo(name)
		}
	}
	lines, err := c.lines(ctx, "--print-logos")
	if err != nil {
		return nil, err
	}
	arts := []Art{}
	for i, logo := range logos {
		if len(lines) == 0 || lines[0] != logo.Name+":" {
			return nil, runtimeError()
		}
		end := len(lines)
		if i+1 < len(logos) {
			end = slices.Index(lines, logos[i+1].Name+":")
		}
		if end < 1 {
			return nil, runtimeError()
		}
		if len(names) == 0 || slices.ContainsFunc(names, logo.matches) {
			arts = append(arts, Art{logo.Name, strings.Join(lines[1:end], "\n")})
		}
		lines = lines[end:]
	}
	return arts, nil
}

func unknownLogo(name string) error {
	return &Error{Code: CodeLogoInvalid, Reason: "unknown_logo", Value: name}
}

// Presets lists the presets by the name that --preset takes.
func (c Client) Presets(ctx context.Context) ([]string, error) {
	lines, err := c.lines(ctx, "--list-presets", "autocompletion")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], presetExtension)
	}
	return lines, err
}

const presetExtension = ".jsonc"

// preset reads a listed preset from the first data folder that holds it.
func (c Client) preset(ctx context.Context, name string) ([]byte, error) {
	names, err := c.Presets(ctx)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSuffix(name, presetExtension)
	if !slices.Contains(names, name) || !filepath.IsLocal(name) {
		return nil, Usage("unknown_preset", name)
	}
	folders, err := c.DataPaths(ctx)
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		path := filepath.Join(folder, "presets", name+presetExtension)
		if _, err := os.Stat(path); err == nil {
			return readInput(path, configLimit)
		}
	}
	return nil, Usage("unknown_preset", name)
}

// Features lists the features that this fastfetch was built with.
func (c Client) Features(ctx context.Context) ([]string, error) {
	return c.lines(ctx, "--list-features")
}

// ConfigPaths lists the folders where fastfetch looks for a config.
func (c Client) ConfigPaths(ctx context.Context) ([]string, error) {
	return c.folders(ctx, "--list-config-paths")
}

// DataPaths lists the folders where fastfetch looks for presets and logos.
func (c Client) DataPaths(ctx context.Context) ([]string, error) {
	return c.folders(ctx, "--list-data-paths")
}

// folders keeps the order of the search, and drops a folder that fastfetch names again.
func (c Client) folders(ctx context.Context, operation string) ([]string, error) {
	lines, err := c.lines(ctx, operation)
	if err != nil {
		return nil, err
	}
	folders := []string{}
	for _, line := range lines {
		if !filepath.IsAbs(line) {
			return nil, runtimeError()
		}
		if !slices.Contains(folders, line) {
			folders = append(folders, line)
		}
	}
	return folders, nil
}

// Structure lists the modules of the default report, in order.
func (c Client) Structure(ctx context.Context) ([]string, error) {
	lines, err := c.lines(ctx, "--print-structure")
	if err != nil {
		return nil, err
	}
	names := strings.Split(lines[0], ":")
	if len(lines) != 1 || slices.Contains(names, "") {
		return nil, runtimeError()
	}
	return names, nil
}
