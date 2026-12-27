// Package programs binds a command's declared programs for dispatch and direct handler tests.
package programs

import "github.com/pascalandy/nicely/sdk/contract"

// Set is embedded privately in provider.Call. Only this package can invoke its setter.
type Set map[string]contract.Requirement

func (s *Set) bindPrograms(entries Set) { *s = entries }

// Bind replaces the call's previous bindings, including when the command path is unknown.
func Bind(call interface{ bindPrograms(Set) }, manifest contract.Manifest, path string) {
	cmd, _ := manifest.Command(path)
	entries := Set{}
	for _, name := range cmd.Requires.Bins {
		if req, ok := manifest.Requirements[name]; ok {
			entries[name] = req
		}
	}
	call.bindPrograms(entries)
}
