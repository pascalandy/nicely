// Package finish checks the entire approved selection without changing the attempt or publishing it.
package finish

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/review"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

const latest = "live-report.sha256"

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Execute records the report identity only for a complete, clean run. Keep earlier audits for diagnosis.
func Execute(ctx context.Context, w *workspace.Workspace, b live.Binding, p live.Plan) (live.Report, error) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		return live.Report{}, fmt.Errorf("live execution requires NCLY_DISTILL_LIVE=1")
	}
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return live.Report{}, err
	}
	defer func() { _ = root.Close() }()
	if err := root.Remove(latest); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return live.Report{}, err
	}
	report, err := live.Run(ctx, w, b, p)
	if err != nil || !report.Clean || len(report.Missing) != 0 {
		return report, errors.Join(err, fmt.Errorf("no complete live report. Check the assertions and cleanup"))
	}
	data, err := json.Marshal(report)
	if err != nil {
		return report, err
	}
	f, err := root.OpenFile(latest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return report, err
	}
	_, err = f.WriteString(digest(data))
	return report, errors.Join(err, f.Close())
}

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

type key struct{ job, id string }

func index(report live.Report) (map[key]live.Receipt, error) {
	if !report.Clean || len(report.Missing) > 0 || len(report.Receipts) == 0 {
		return nil, fmt.Errorf("repeat live verification with all assertions and successful cleanup")
	}
	receipts := map[key]live.Receipt{}
	for _, r := range report.Receipts {
		k := key{r.Job, r.Assertion}
		if _, seen := receipts[k]; seen || !r.Passed || !r.Clean {
			return nil, fmt.Errorf("%s/%s: repeat duplicate or failed assertion and cleanup", r.Job, r.Assertion)
		}
		receipts[k] = r
	}
	return receipts, nil
}

// Check replays the latest complete CLI report against the clean reviewed checkout and the owned build.
func Check(w *workspace.Workspace, b live.Binding, p live.Plan, frozen *selection.Frozen) error {
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return fmt.Errorf("restore the owned workspace: %w", err)
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile("records/progress.toml")
	if err != nil {
		return fmt.Errorf("restore records/progress.toml for the approved selection")
	}
	progress, ds := records.DecodeProgress("progress.toml", data)
	if len(ds) > 0 {
		return fmt.Errorf("correct progress.toml: %v", ds[0])
	}
	if err := progressCheck(frozen, progress, b.Version); err != nil {
		return err
	}
	if entries, err := os.ReadDir(w.Target()); err != nil || len(entries) != 0 {
		return fmt.Errorf("target is dirty or absent. Restore the empty owned target")
	}
	pin, err := root.ReadFile(latest)
	if err != nil || !regexp.MustCompile("^[a-f0-9]{64}$").Match(pin) {
		return fmt.Errorf("missing live proof. Run distill live and verify cleanup")
	}
	data, err = root.ReadFile("evidence/live/" + string(pin) + ".json")
	var report live.Report
	if err != nil || digest(data) != string(pin) || json.Unmarshal(data, &report) != nil {
		return fmt.Errorf("missing or changed live report. Repeat live verification and cleanup")
	}
	receipts, err := index(report)
	if err != nil {
		return err
	}
	for _, c := range p.Cases {
		for _, a := range c.Assertions {
			k := key{a.Job, a.ID}
			r, ok := receipts[k]
			if !ok || c.Skip || r.Revision != p.Build.Revision {
				return fmt.Errorf("%s/%s: repeat missing, skipped or stale assertion", a.Job, a.ID)
			}
			if err := live.Resolve(w, b, p, a, r); err != nil {
				return err
			}
			delete(receipts, k)
		}
	}
	if len(receipts) != 0 {
		return fmt.Errorf("restore the full assertion plan and run live again")
	}
	for _, job := range frozen.Expected(0) {
		if len(b.Required[job]) == 0 {
			return fmt.Errorf("%s: restore required assertions", job)
		}
		for _, id := range b.Required[job] {
			if !slices.ContainsFunc(report.Receipts, func(r live.Receipt) bool { return r.Job == job && r.Assertion == id }) {
				return fmt.Errorf("%s/%s: run missing assertion", job, id)
			}
		}
	}
	if err := registrations(b.Repository, b.Tool, b.Executable); err != nil {
		return err
	}
	result, err := review.Check(w, review.Binding{Attempt: b.Attempt, SelectionSHA256: b.SelectionSHA256, Repository: b.Repository}, nil)
	if err != nil {
		return fmt.Errorf("restore independent review: %w", err)
	}
	if result.Diagnostic != "" {
		return errors.New(result.Diagnostic)
	}
	if result.ApprovedRevision == "" || result.ApprovedRevision != p.Build.Revision {
		return fmt.Errorf("obtain independent approval for this build revision")
	}
	return nil
}

// The files that register a provider for tool discovery.
const (
	GraphFile = "docs/tool-graph/graph.toml"
	GuideFile = "skills/use-nicely/SKILL.md"
)

// Registered checks the graph and the job description that agents use for tool discovery.
// On an error, the file is the one to fix. An empty executable accepts the executable of the entry.
func Registered(repo, tool, executable string) (file string, err error) {
	type entry struct{ Kind, Status, Provider, Executable string }
	var graph struct{ Tool map[string]entry }
	_, err = toml.DecodeFile(filepath.Join(repo, GraphFile), &graph)
	// The entry named as the tool decides alone. The graph may name a tool as requested, and then its provider finds it.
	entries := graph.Tool
	if own, ok := entries[tool]; ok {
		entries = map[string]entry{tool: own}
	}
	names := []string{tool}
	for name, entry := range entries {
		same := executable == "" || entry.Executable == "" || entry.Executable == executable
		if entry.Kind == "cli" && entry.Provider == tool && entry.Status == "distilled" && same {
			names = append(names, name)
		}
	}
	if err != nil || len(names) == 1 {
		return GraphFile, fmt.Errorf("restore the distilled %s provider in the tool graph", tool)
	}
	data, err := os.ReadFile(filepath.Join(repo, GuideFile))
	header, ok := strings.CutPrefix(string(data), "---\n")
	header, _, end := strings.Cut(header, "\n---\n")
	var skill struct{ Name, Description string }
	if err != nil || !ok || !end || yaml.Unmarshal([]byte(header), &skill) != nil || skill.Name != "use-nicely" {
		return GuideFile, fmt.Errorf("restore use-nicely skill metadata")
	}
	named := slices.ContainsFunc(names, func(name string) bool {
		return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\b`).MatchString(skill.Description)
	})
	if !named || len(strings.Fields(skill.Description)) < 3 || tool == "qpdf" && !regexp.MustCompile(`(?i)\b(inspect(ing)?|check(ing)?|count(ing)?)\b[^.]*\bPDFs?\b`).MatchString(skill.Description) {
		return GuideFile, fmt.Errorf("add the %s jobs to the use-nicely description", tool)
	}
	return "", nil
}

func registrations(repo, tool, executable string) error {
	if _, err := Registered(repo, tool, executable); err != nil {
		return err
	}
	return clientBoundary(filepath.Join(repo, "providers", tool), tool)
}

func clientBoundary(dir, tool string) error {
	found, used := false, false
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected provider source link")
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if filepath.Dir(path) == filepath.Join(dir, "client") {
			found = true
			return nil
		}
		osName := "os"
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			switch name {
			case "os/exec", "syscall", "golang.org/x/sys/unix", "golang.org/x/sys/windows", "net/http", "github.com/pascalandy/nicely/sdk/wrap", "github.com/pascalandy/nicely/sdk/runner":
				return fmt.Errorf("direct %s import outside client", name)
			case "github.com/pascalandy/nicely/providers/" + tool + "/client":
				used = used || imp.Name == nil || imp.Name.Name != "_"
			case "os":
				if imp.Name != nil {
					osName = imp.Name.Name
				}
			}
		}
		for node := range ast.Preorder(f) {
			if sel, ok := node.(*ast.SelectorExpr); ok && sel.Sel.Name == "StartProcess" {
				if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == osName {
					return fmt.Errorf("direct process call")
				}
			}
			if id, ok := node.(*ast.Ident); ok && osName == "." && id.Name == "StartProcess" {
				return fmt.Errorf("direct process call")
			}
		}
		return nil
	})
	if err != nil || !found || !used {
		return fmt.Errorf("verify provider sources and route every tool call through the %s client", tool)
	}
	return nil
}
