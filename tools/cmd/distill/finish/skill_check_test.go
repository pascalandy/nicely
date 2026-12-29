package finish

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestSkillClaims(t *testing.T) {
	m := contract.Manifest{Domain: "demo", Commands: []contract.Command{
		{Path: []string{"demo"}}, {Path: []string{"demo", "list"}}, {Path: []string{"demo", "items"}}, {Path: []string{"demo", "items", "list"}},
	}}
	for text, want := range map[string]string{
		"Run `ncly describe demo <command> --json` for flags and schemas.":                                             "",
		"Run `ncly describe demo items [command] --json` for flags.":                                                   "",
		"Run `ncly describe demo --json` to list commands, or `ncly describe demo list --json` for flags and schemas.": "",
		"Run `ncly describe demo --json` to list commands, or `ncly describe demo <command> --json` for flags.":        "",
		"Use `ncly demo items list input --json` or `ncly demo items`.":                                                "",
		"Run `ncly describe demo items list --json` for flags.":                                                        "",
		"Run `ncly describe demo --json` to list commands.":                                                            "",
		"Use `ncly demo` or `ncly demo unknown`.":                                                                      "skill_unknown_command",
		"Use `ncly demo items typo`.":                                                                                  "skill_unknown_command",
		"Run `ncly describe demo --json` for exact schemas, flags, and error codes.":                                   "skill_false_discovery",
		"Run `ncly describe demo items --json` for flags.":                                                             "skill_false_discovery",
	} {
		ds := checkSkill(text, m)
		if want == "" && len(ds) > 0 || want != "" && (len(ds) != 1 || ds[0].Field != want) {
			t.Errorf("%s: %v", text, ds)
		}
	}
}
