package finish

import (
	"fmt"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

func progressCheck(frozen *selection.Frozen, p records.Progress, version string) error {
	report, ds := frozen.Check(p, 0)
	if len(ds) > 0 {
		return fmt.Errorf("correct progress.toml: %v", ds[0])
	}
	if report.Expected == 0 || len(report.Missing) > 0 {
		return fmt.Errorf("complete all selected jobs, including earlier waves: %v", report.Missing)
	}
	ids := frozen.Expected(0)
	for _, row := range p.Jobs {
		if slices.Contains(ids, row.ID) && row.ToolVersion != version {
			return fmt.Errorf("%s: repeat live verification for the selected tool version", row.ID)
		}
	}
	return nil
}
