package finish

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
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
			return fmt.Errorf("%s: tool_version differs from the selected tool version; repeat live verification", row.ID)
		}
	}
	return nil
}

func candidateProgress(repo, tool, revision string, frozen *selection.Frozen, progress records.Progress, version string) error {
	if !records.IsID(tool) || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(revision) {
		return fmt.Errorf("restore the reviewed revision and provider identity")
	}
	path := "providers/" + tool + "/progress.toml"
	cmd := exec.Command("git", "--no-replace-objects", "-C", repo, "show", revision+":"+path)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%s: restore the progress record in the reviewed revision", path)
	}
	candidate, ds := records.DecodeProgress(path, data)
	if len(ds) != 0 {
		return fmt.Errorf("correct %s: %v", path, ds[0])
	}
	workspaceStates, candidateStates := map[string]string{}, map[string]string{}
	for _, row := range progress.Jobs {
		workspaceStates[row.ID] = row.Status
	}
	for _, row := range candidate.Jobs {
		candidateStates[row.ID] = row.Status
	}
	for _, id := range frozen.Expected(0) {
		state := candidateStates[id]
		if state == "" {
			state = "missing row"
		}
		if state != workspaceStates[id] {
			return fmt.Errorf("%s: candidate status %s differs from workspace status %s; reconcile progress records and review the revision", id, state, workspaceStates[id])
		}
	}
	if err := progressCheck(frozen, candidate, version); err != nil {
		return fmt.Errorf("correct candidate %s: %w", path, err)
	}
	return nil
}
