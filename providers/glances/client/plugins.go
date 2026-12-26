package client

import "slices"

// Plugin says which commands can use one plugin of glances.
type Plugin struct {
	Name string
	// Read and Sample are for glances read and glances sample.
	Read, Sample bool
	// CSV and JSON are for the two exports.
	CSV, JSON bool
	// Default puts the plugin in an export that names none.
	Default bool
}

// plugins holds the plugins that need no configuration file. amps, cloud,
// folders, llm_reporter, and ports work only with one. Processes come and go,
// so they have no fixed columns. glances never exports the last three.
var plugins = []Plugin{
	{Name: "connections", Read: true, Sample: true, CSV: true, JSON: true},
	{Name: "containers", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "core", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "cpu", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "diskio", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "fs", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "gpu", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "ip", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "irq", Read: true, Sample: true, CSV: true, JSON: true},
	{Name: "load", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "mem", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "memswap", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "mpp", Read: true, Sample: true, CSV: true, JSON: true},
	{Name: "network", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "now", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "npu", Read: true, Sample: true, CSV: true, JSON: true},
	{Name: "percpu", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "processcount", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "processlist", Read: true, JSON: true},
	{Name: "programlist", Read: true, JSON: true},
	{Name: "raid", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "sensors", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "smart", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "system", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "uptime", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "vms", Read: true, Sample: true, CSV: true, JSON: true},
	{Name: "wifi", Read: true, Sample: true, CSV: true, JSON: true, Default: true},
	{Name: "psutilversion", Read: true, Sample: true},
	{Name: "quicklook", Read: true, Sample: true},
	{Name: "version", Read: true, Sample: true},
}

// Lookup returns what the commands can do with a plugin. An unknown one allows nothing.
func Lookup(name string) Plugin {
	for _, p := range plugins {
		if p.Name == name {
			return p
		}
	}
	return Plugin{Name: name}
}

// choose checks the names that a caller gave, and drops the repeated ones.
func choose(names []string, allowed func(Plugin) bool) ([]string, error) {
	var chosen []string
	for _, name := range names {
		if !allowed(Lookup(name)) {
			return nil, Usage("unknown_plugin", name)
		}
		if !slices.Contains(chosen, name) {
			chosen = append(chosen, name)
		}
	}
	return chosen, nil
}

func defaults() []string {
	var names []string
	for _, p := range plugins {
		if p.Default {
			names = append(names, p.Name)
		}
	}
	return names
}
