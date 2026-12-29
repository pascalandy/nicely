package finish

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

// Review checks one provider without executing it or applying the catalog baseline.
func Review(files fs.FS, tool string, p records.Progress, frozen *selection.Frozen) (int, []records.Diagnostic) {
	var ds []records.Diagnostic
	read := func(name string, optional bool) []byte {
		data, err := fs.ReadFile(files, name)
		if err != nil && (!optional || !errors.Is(err, fs.ErrNotExist)) {
			ds = append(ds, records.Diagnostic{File: name, Field: "record", Message: records.ReadError(err, "cannot read "+name)})
		}
		return data
	}
	m, err := contract.ParseManifest(read("manifest.toml", false), tool)
	if len(ds) > 0 {
		return 0, ds
	}
	if err != nil {
		return 0, []records.Diagnostic{{File: "manifest.toml", Field: "manifest", Message: err.Error()}}
	}
	for _, issue := range contract.AuditManifest(m) {
		field := strings.TrimPrefix(issue.Rule, "extension.")
		message := issue.Error()
		if field == "schema_missing_property" {
			message = fmt.Sprintf("%s missing %q", issue.Data["Name"], issue.Data["Property"])
			field = "schema_incomplete"
		}
		ds = append(ds, records.Diagnostic{File: "manifest.toml", Field: field, Job: fmt.Sprint(issue.Data["Path"]), Message: message})
	}
	skill := read("skill/SKILL.md", false)
	ds = append(ds, checkSkill(string(skill), m)...)
	required, err := live.Required(frozen.Coverage(), frozen.Expected(0))
	if err != nil {
		return 0, append(ds, records.Diagnostic{File: "inventory.toml", Field: "coverage", Message: err.Error()})
	}
	planned, issues := live.ReviewPlan(read("live.json", true), m, p, required)
	return planned, append(ds, issues...)
}
