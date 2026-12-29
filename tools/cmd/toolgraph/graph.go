package main

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// graphFile is the tool graph of D079. The README.md beside it describes its keys.
const graphFile = "docs/tool-graph/graph.toml"

// The values of a tool's kind, status, and access, and the platforms of an install, each in the order of a count.
var (
	kinds     = []string{"cli", "api", "os"}
	statuses  = []string{"distilled", "candidate"}
	accesses  = []string{"open", "account", "paid"} // a tool may leave its access out, and a count names it unknown
	platforms = []string{"macos", "linux"}
)

// executableName is the name of a program as a PATH search takes it.
var executableName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// graph is the tool graph: its collections and its tools, in the order of the file.
type graph struct {
	collections []collection
	tools       []tool
}

// collection is a table [collection.<id>].
type collection struct {
	id    string
	Label string   `toml:"label"`
	Have  string   `toml:"have"`
	Asks  string   `toml:"asks"`
	Issue int      `toml:"issue"` // 0 while the collection has no GitHub issue
	Notes []string `toml:"notes"`
}

// tool is a table [tool.<name>]. The first of its collections is its main collection.
type tool struct {
	name        string
	Kind        string             `toml:"kind"`
	Collections []string           `toml:"collections"`
	Evidence    string             `toml:"evidence"`
	Status      string             `toml:"status"`
	Provider    string             `toml:"provider"` // the provider of a distilled tool
	External    bool               `toml:"external"`
	Executable  string             `toml:"executable"` // empty when the program has the name of the tool
	Access      string             `toml:"access"`     // empty while nobody verified what the tool asks of its user
	Install     map[string]install `toml:"install"`    // by platform
}

// install says how a tool gets onto a machine of one platform.
// With names the tool that runs Command, an edge of the graph, and a root has none.
type install struct {
	With    string `toml:"with"`
	Command string `toml:"command"`
}

// tool returns the tool named name, or nil.
func (g graph) tool(name string) *tool {
	if i := slices.IndexFunc(g.tools, func(t tool) bool { return t.name == name }); i >= 0 {
		return &g.tools[i]
	}
	return nil
}

// loadGraph reads graphFile in fsys, the root of a repository.
// It returns the graph, and one problem per broken rule, as "<file>: <what to fix>".
func loadGraph(fsys fs.FS) (graph, []string, error) {
	data, err := fs.ReadFile(fsys, graphFile)
	if err != nil {
		return graph{}, nil, err
	}
	var file struct {
		Collection map[string]collection `toml:"collection"`
		Tool       map[string]tool       `toml:"tool"`
	}
	meta, err := toml.Decode(string(data), &file)
	if err != nil {
		// TOML refuses a table that the file defines twice, so a collection ID or a tool name appears once.
		return graph{}, []string{fmt.Sprintf("%s: the file does not parse: %v", graphFile, err)}, nil
	}
	var g graph
	var problems []string
	problem := func(format string, args ...any) {
		problems = append(problems, graphFile+": "+fmt.Sprintf(format, args...))
	}
	for _, key := range meta.Undecoded() {
		problem("the key %q is unknown. README.md beside the file lists the keys", key)
	}
	// A map has no order, and the keys of the file give the order of its tables.
	seen := map[string]bool{}
	for _, key := range meta.Keys() {
		if len(key) < 2 || seen[key[0]+"\x00"+key[1]] {
			continue
		}
		seen[key[0]+"\x00"+key[1]] = true
		switch key[0] {
		case "collection":
			c := file.Collection[key[1]]
			c.id = key[1]
			g.collections = append(g.collections, c)
		case "tool":
			t := file.Tool[key[1]]
			t.name = key[1]
			g.tools = append(g.tools, t)
		}
	}
	issues := map[int]string{}
	for _, c := range g.collections {
		for _, k := range []struct{ name, value string }{{"label", c.Label}, {"have", c.Have}, {"asks", c.Asks}} {
			if k.value == "" {
				problem("the collection %q lacks the required key %q", c.id, k.name)
			}
		}
		if !meta.IsDefined("collection", c.id, "notes") {
			problem("the collection %q lacks the required key %q", c.id, "notes")
		}
		switch other, taken := issues[c.Issue]; {
		case !meta.IsDefined("collection", c.id, "issue"):
		case c.Issue < 1:
			problem("the collection %q has the issue %d, which is no GitHub issue number. Remove the key until the issue exists", c.id, c.Issue)
		case taken:
			problem("the collections %q and %q have the same issue %d", other, c.id, c.Issue)
		default:
			issues[c.Issue] = c.id
		}
	}
	for _, t := range g.tools {
		// The decoder drops an install that is no table, so the check names an install that holds no platform.
		if meta.IsDefined("tool", t.name, "install") && len(t.Install) == 0 {
			problem("the tool %q has an install that holds no platform. Write [tool.%s.install.macos] or [tool.%s.install.linux]", t.name, t.name, t.name)
		}
		if meta.IsDefined("tool", t.name, "executable") && t.Executable == "" {
			problem("the tool %q has an empty executable. Name the program, or leave the key out", t.name)
		}
		if t.Status == "distilled" && t.Provider != "" && !t.External {
			name := "providers/" + t.Provider + "/manifest.toml"
			if info, err := fs.Stat(fsys, name); err != nil || !info.Mode().IsRegular() || strings.Contains(t.Provider, "/") {
				problem("the tool %q needs %s or external = true", t.name, name)
			}
		}
		problems = append(problems, g.toolProblems(t)...)
	}
	return g, problems, nil
}

// toolProblems returns what one tool breaks: a missing key, a value outside its set, or an edge that reaches no node.
func (g graph) toolProblems(t tool) []string {
	var problems []string
	problem := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s: the tool %q ", graphFile, t.name)+fmt.Sprintf(format, args...))
	}
	oneOf := func(key, value string, values []string) {
		switch {
		case value == "":
			problem("lacks the required key %q", key)
		case !slices.Contains(values, value):
			problem("has the %s %q, which must be one of %s", key, value, strings.Join(values, ", "))
		}
	}
	oneOf("kind", t.Kind, kinds)
	oneOf("status", t.Status, statuses)
	if t.Access != "" {
		oneOf("access", t.Access, accesses)
	}
	switch {
	case t.Executable == "":
	case t.Kind != "cli":
		problem("names the executable %q, and its kind is not cli", t.Executable)
	case t.Executable == t.name:
		problem("names the executable %q, which is its own name. Leave the key out", t.Executable)
	case !executableName.MatchString(t.Executable):
		problem("has the executable %q, which must be one name without a path or arguments", t.Executable)
	}
	if t.Evidence == "" {
		problem("lacks the required key %q", "evidence")
	}
	if len(t.Collections) == 0 {
		problem("names no collection under collections. The first one is its main collection")
	}
	for i, id := range t.Collections {
		switch {
		case !slices.ContainsFunc(g.collections, func(c collection) bool { return c.id == id }):
			problem("names %q under collections, and no table [collection.%s] exists", id, id)
		case slices.Contains(t.Collections[:i], id):
			problem("names %q twice under collections", id)
		}
	}
	switch {
	case t.Status == "distilled" && t.Provider == "":
		problem("is distilled and names no provider")
	case t.Status != "distilled" && t.Provider != "":
		problem("names the provider %q, and its status is not distilled", t.Provider)
	case t.Status != "distilled" && t.External:
		problem("sets external = true, which requires distilled status")
	}
	for _, platform := range sortedKeys(t.Install) {
		entry := t.Install[platform]
		if !slices.Contains(platforms, platform) {
			problem("has an install for %q, which must be one of %s", platform, strings.Join(platforms, ", "))
			continue
		}
		if entry.Command == "" {
			problem("lacks the required key %q in its install for %s", "command", platform)
		}
		if entry.With != "" && g.tool(entry.With) == nil {
			problem("installs with %q on %s, and no table [tool.%s] exists", entry.With, platform, entry.With)
		}
		// Each tool of a loop finds the same loop, and only the first by name reports it.
		if nodes, end := g.chain(t.name, platform); end == endsInLoop && t.name == slices.Min(nodes) {
			problem("starts an install chain on %s that loops: %s, then %s again", platform, strings.Join(nodes, ", "), t.name)
		}
	}
	return problems
}

// The ways an install chain ends.
const (
	endsAtRoot  = "root"    // a tool of kind os without an install, or a command without with
	endsUnknown = "unknown" // a tool without an install on the platform
	endsInLoop  = "loop"    // the chain returns to its first tool
)

// chain follows with from the tool named start on one platform, and returns the tools it meets and how it ends.
// A chain that enters a loop without its first tool ends as unknown, since that loop is the problem of another tool.
func (g graph) chain(start, platform string) (nodes []string, end string) {
	for name := start; ; {
		if slices.Contains(nodes, name) {
			if name == start {
				return nodes, endsInLoop
			}
			return nodes, endsUnknown
		}
		t := g.tool(name)
		if t == nil {
			return nodes, endsUnknown
		}
		nodes = append(nodes, name)
		entry, found := t.Install[platform]
		switch {
		case !found && t.Kind == "os":
			return nodes, endsAtRoot
		case !found:
			return nodes, endsUnknown
		case entry.With == "":
			return nodes, endsAtRoot
		}
		name = entry.With
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
