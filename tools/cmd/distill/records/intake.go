package records

import (
	"io/fs"
	"regexp"
	"strings"
)

var envName = regexp.MustCompile("^[A-Z_][A-Z0-9_]*$")

// CheckIntake validates the provider's research notes against its saved sources.
// A nil location set means that the provider has no inventory yet.
func CheckIntake(files fs.FS, locations map[string]bool) []Diagnostic {
	const file = "intake.toml"
	data, err := fs.ReadFile(files, file)
	if err != nil {
		return []Diagnostic{{File: file, Field: "record", Message: ReadError(err, "cannot read intake")}}
	}
	r, ds := ParseTable(file, data)
	if ds != nil {
		return ds
	}
	if r.Has("format_version") || r.Has("contract_version") {
		r.ReadVersions()
	}
	facts := r.Tables("facts", true)
	if len(facts) == 0 {
		r.Issue("facts", "record at least one fact")
	}
	for _, f := range facts {
		f.String("statement", true)
		switch f.String("kind", true) {
		case "sourced":
			source := f.String("source", true)
			f.String("revision", true)
			f.String("read", true)
			if locations != nil && singleSource(source) && !locations[source] {
				// Supplementary experiment captures can postdate the frozen inventory. Both callers supply regular files only.
				if _, err := fs.ReadFile(files, source); err != nil {
					f.Issue("source", ReadError(err, "name an inventoried source or a saved regular capture"))
				}
			}
		case "unknown":
			if f.Has("id") && !IsID(f.String("id", true)) {
				f.Issue("id", "expected a kebab-case ID")
			}
		case "inference":
		default:
			f.Issue("kind", "expected sourced, inference or unknown")
		}
		f.Finish()
	}
	for _, e := range r.Tables("experiments", false) {
		e.String("command", true)
		e.String("result", true)
		e.Finish()
	}
	for _, v := range r.Tables("env_vars", false) {
		if !envName.MatchString(v.String("name", true)) {
			v.Issue("name", "expected an uppercase environment variable name")
		}
		v.String("effect", true)
		switch v.String("handling", true) {
		case "set", "strip", "passthrough", "ignored":
		default:
			v.Issue("handling", "expected set, strip, passthrough or ignored")
		}
		v.Finish()
	}
	for _, p := range r.Tables("disabled_protections", false) {
		if !IsID(p.String("feature", true)) {
			p.Issue("feature", "expected a kebab-case feature")
		}
		p.String("reason", true)
		p.String("flag", true)
		p.Finish()
	}
	return r.Finish()
}

func singleSource(source string) bool {
	return strings.HasPrefix(source, "sources/") && !strings.Contains(source, " and ") && !strings.Contains(source, ", ") && !strings.Contains(source, " (")
}
