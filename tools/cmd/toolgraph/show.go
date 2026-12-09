package main

import (
	"fmt"
	"slices"
	"strings"
)

// tally counts tools by one of their values, in the order of values, such as "285 cli, 50 api, 27 os".
func tally(tools []tool, values []string, value func(tool) string) string {
	var parts []string
	for _, v := range values {
		n := 0
		for _, t := range tools {
			if value(t) == v {
				n++
			}
		}
		parts = append(parts, fmt.Sprintf("%d %s", n, v))
	}
	return strings.Join(parts, ", ")
}

// summary counts the tools by status and by kind, then the install chains of each platform by how they end.
func (g graph) summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s holds %d collections and %d tools\n", graphFile, len(g.collections), len(g.tools))
	fmt.Fprintf(&b, "status  %s, still to do\n", tally(g.tools, statuses, func(t tool) string { return t.Status }))
	fmt.Fprintf(&b, "kind    %s\n", tally(g.tools, kinds, func(t tool) string { return t.Kind }))
	fmt.Fprintf(&b, "access  %s\n", tally(g.tools, append(slices.Clone(accesses), "unknown"), func(t tool) string {
		if t.Access == "" {
			return "unknown" // nobody verified it yet
		}
		return t.Access
	}))
	for _, platform := range platforms {
		ends := map[string]int{}
		for _, t := range g.tools {
			if _, found := t.Install[platform]; found {
				_, end := g.chain(t.name, platform)
				ends[end]++
			}
		}
		recorded := ends[endsAtRoot] + ends[endsUnknown]
		fmt.Fprintf(&b, "%-7s %d tools have an install: %d chains reach a root, and %d reach none. %d tools have no install\n",
			platform, recorded, ends[endsAtRoot], ends[endsUnknown], len(g.tools)-recorded)
	}
	return b.String()
}

// describe prints one tool, then its install chain on each platform down to the root command, one tool per line.
func (g graph) describe(t tool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s, %s", t.name, t.Kind, t.Status)
	if t.Provider != "" {
		fmt.Fprintf(&b, " by the provider %s", t.Provider)
	}
	if t.Access != "" {
		fmt.Fprintf(&b, ", access %s", t.Access)
	}
	fmt.Fprintf(&b, ", in %s\n", strings.Join(t.Collections, ", "))
	if t.Kind == "os" && len(t.Install) == 0 {
		// Only a with edge says on which platform a tool of kind os ships.
		b.WriteString("  ships with a system, so it has no install. The graph does not say which system\n")
		return b.String()
	}
	if t.Kind == "api" && len(t.Install) == 0 {
		b.WriteString("  a web service, so it has no install\n")
		return b.String()
	}
	for _, platform := range platforms {
		fmt.Fprintln(&b, platform)
		nodes, _ := g.chain(t.name, platform)
		for _, name := range nodes {
			node := g.tool(name)
			entry, found := node.Install[platform]
			switch {
			case !found && node.Kind == "os":
				fmt.Fprintf(&b, "  %s: ships with the system, the root\n", name)
			case !found:
				fmt.Fprintf(&b, "  %s: no install in the graph yet, so the chain has no root\n", name)
			case entry.With == "":
				fmt.Fprintf(&b, "  %s: %s, the root\n", name, entry.Command)
			default:
				fmt.Fprintf(&b, "  %s: %s\n", name, entry.Command)
			}
		}
	}
	return b.String()
}
