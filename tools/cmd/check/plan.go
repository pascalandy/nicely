package main

type target struct {
	Module    string `json:"module"`
	Package   string `json:"package"`
	Dir       string `json:"dir"`
	Fresh     bool   `json:"uncached"`
	TestsOnly bool   `json:"tests_only,omitempty"`
	// Race marks a package that changed, or that imports what changed, when the full tier races it.
	Race bool `json:"race,omitempty"`
}

type plan struct {
	Tier        string   `json:"tier"`
	Base        string   `json:"base"`
	Head        string   `json:"head"`
	Paths       []string `json:"paths"`
	Reasons     []string `json:"reasons"`
	Targets     []target `json:"targets"`
	Integration bool     `json:"integration"`
	// Shared code changed, so the whole check also runs the script tests and the template test.
	Shared bool `json:"shared,omitempty"`
	// Foreign names, for the other system, the packages that a changed file of that system reaches.
	Foreign map[string][]string `json:"foreign,omitempty"`
}
