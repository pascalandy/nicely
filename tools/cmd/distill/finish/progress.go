package finish

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

type revisionFiles struct{ repo, revision, prefix string }

func (r revisionFiles) Open(name string) (fs.File, error) { return nil, fs.ErrNotExist }
func (r revisionFiles) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	path := r.prefix + name
	env := []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}
	cmd := exec.Command("git", "--no-replace-objects", "-C", r.repo, "ls-tree", "-z", r.revision, "--", ":(literal)"+path)
	cmd.Env = env
	entry, err := cmd.Output()
	if err != nil || len(entry) == 0 {
		return nil, fs.ErrNotExist
	}
	mode, _, found := strings.Cut(string(entry), " ")
	if !found || (mode != "100644" && mode != "100755") {
		return nil, fmt.Errorf("%s: %w", path, records.ErrRegularFile)
	}
	cmd = exec.Command("git", "--no-replace-objects", "-C", r.repo, "show", r.revision+":"+path)
	cmd.Env = env
	data, err := cmd.Output()
	if err != nil {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func progressCheck(frozen *selection.Frozen, p records.Progress, version string) error {
	report, ds := frozen.Check(p, 0)
	if len(ds) > 0 {
		return fmt.Errorf("correct progress.toml: %v", ds[0])
	}
	if report.Expected == 0 || len(report.Missing) > 0 {
		return fmt.Errorf("selected jobs not tested in progress.toml, including earlier waves: %v; bring each to tested through the job transitions once its live receipt passes", report.Missing)
	}
	ids := frozen.Expected(0)
	for _, row := range p.Jobs {
		if slices.Contains(ids, row.ID) && row.ToolVersion != version {
			return fmt.Errorf("%s: tool_version differs from the selected tool version; repeat live verification", row.ID)
		}
	}
	return nil
}

func candidateProgress(repo, tool, revision, pin string, progress *records.Progress, version string) error {
	if !records.IsID(tool) || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(revision) {
		return fmt.Errorf("restore the reviewed revision and provider identity")
	}
	files := revisionFiles{repo: repo, revision: revision, prefix: "providers/" + tool + "/"}
	path := "providers/" + tool + "/progress.toml"
	data, err := files.ReadFile("progress.toml")
	if err != nil {
		return fmt.Errorf("%s: %s", path, records.ReadError(err, "restore the progress record in the reviewed revision"))
	}
	candidate, ds := records.DecodeProgress(path, data)
	if len(ds) != 0 {
		return fmt.Errorf("correct %s: %v", path, ds[0])
	}
	candidateFrozen, ds := selection.FreezePinned(files)
	if len(ds) != 0 {
		return fmt.Errorf("providers/%s/%s: %s: %s; restore candidate files and review the revision", tool, ds[0].File, ds[0].Field, ds[0].Message)
	}
	if candidateFrozen.Digest() != pin {
		return fmt.Errorf("providers/%s/selection.sha256: candidate differs from workspace; restore the approved selection and review the revision", tool)
	}
	if _, ds := candidateFrozen.Check(candidate, 0); len(ds) != 0 {
		return fmt.Errorf("providers/%s/%s: %s: %s: %s; correct the candidate and review the revision", tool, ds[0].File, ds[0].Field, ds[0].Job, ds[0].Message)
	}
	// Before execution, the workspace can still have untested jobs. Finish also checks their final statuses.
	if progress == nil {
		return reviewCandidate(files, tool, candidate, candidateFrozen)
	}
	workspaceStates, candidateStates := map[string]string{}, map[string]string{}
	for _, row := range progress.Jobs {
		workspaceStates[row.ID] = row.Status
	}
	for _, row := range candidate.Jobs {
		candidateStates[row.ID] = row.Status
	}
	for _, id := range candidateFrozen.Expected(0) {
		state := candidateStates[id]
		if state == "" {
			state = "missing row"
		}
		if state != workspaceStates[id] {
			return fmt.Errorf("%s: candidate status %s differs from workspace status %s; reconcile progress records and review the revision", id, state, workspaceStates[id])
		}
	}
	if err := progressCheck(candidateFrozen, candidate, version); err != nil {
		return fmt.Errorf("correct candidate %s: %w", path, err)
	}
	return reviewCandidate(files, tool, candidate, candidateFrozen)
}
