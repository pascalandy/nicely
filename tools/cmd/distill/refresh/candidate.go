package refresh

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Candidate prepares a binding for an explicit live.Run in the same workspace.
// Use the owned records as Old. Only the upstream version comes from the candidate.
func Candidate(r Request, repository string) (live.Binding, error) {
	e := r.Evidence
	if !r.Access || e.Workspace == nil {
		return live.Binding{}, fmt.Errorf("candidate requires access to the owned workspace")
	}
	if _, err := workspace.Open(e.Workspace.Dir(), e.Attempt); err != nil {
		return live.Binding{}, fmt.Errorf("candidate workspace does not match the attempt")
	}
	path, err := filepath.EvalSymlinks(repository)
	if err != nil || !filepath.IsAbs(path) || path != repository {
		return live.Binding{}, fmt.Errorf("supply the canonical checkout root")
	}
	root, err := os.OpenRoot(e.Workspace.Dir())
	if err != nil {
		return live.Binding{}, fmt.Errorf("cannot open candidate workspace")
	}
	defer func() { _ = root.Close() }()
	pin, err := root.ReadFile("records/selection.sha256")
	if err != nil || strings.TrimSpace(string(pin)) != r.SelectionSHA256 {
		return live.Binding{}, fmt.Errorf("restore the approved workspace selection")
	}
	records, err := root.OpenRoot("records")
	if err != nil {
		return live.Binding{}, fmt.Errorf("cannot open approved workspace records")
	}
	defer func() { _ = records.Close() }()
	r.Old = records.FS()
	s, err := load(r)
	if err != nil {
		return live.Binding{}, err
	}
	s.binding.Repository = path
	return s.binding, nil
}
