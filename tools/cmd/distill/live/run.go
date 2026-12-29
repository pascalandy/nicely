package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Sandbox is empty only in tests of the harness itself. Run always confines the provider.
type harnessInput struct {
	Tool, Executable, Target   string
	Env, Sandbox               []string
	Hashes, Fixtures, Commands map[string]string
	Models                     map[string]string // The path of each model, by its name in the assertion folder.
	Timeout                    time.Duration
	Cases                      []Case
}

// Run uses the verified Go toolchain and only local commands of the approved tool.
func Run(ctx context.Context, w *workspace.Workspace, b Binding, p Plan) (report Report, resultErr error) {
	if err := validate(w, b, p); err != nil {
		return report, err
	}
	list, err := programsOf(b, p)
	if err != nil {
		return report, err
	}
	if err := sandboxReady(ctx); err != nil {
		return report, err
	}
	models, err := modelFiles(p)
	if err != nil {
		return report, err
	}
	given, err := inputsOf(p)
	if err != nil {
		return report, err
	}
	timeout, runTimeout, err := p.Limits.effective()
	if err != nil {
		return report, err
	}
	//nolint:staticcheck // Bind the compiler to the running toolchain.
	goPath := filepath.Join(runtime.GOROOT(), "bin", "go")
	if p.Go != "" && !sameExecutable(p.Go, goPath) || p.Build.Go != "" && !sameExecutable(p.Build.Go, goPath) {
		return report, fmt.Errorf("untrusted Go toolchain")
	}
	p.Go, p.Build.Go = goPath, goPath
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return report, err
	}
	stage, err := os.MkdirTemp(filepath.Join(w.Dir(), "tmp"), "live-")
	if err != nil {
		return report, errors.Join(err, root.Close())
	}
	target := ""
	// Remove exactly these generated directories. Ownership checks prevent sibling or redirected cleanup.
	defer func() {
		_, err := workspace.Open(w.Dir(), b.Attempt)
		if err == nil && target != "" {
			err = root.RemoveAll(filepath.Join("target", filepath.Base(target)))
		}
		// The pinned root owns this exact stage even when target creation or validation fails.
		err = errors.Join(err, root.RemoveAll(filepath.Join("tmp", filepath.Base(stage))), root.Close())
		_, remaining := os.Lstat(stage)
		entries, targetErr := os.ReadDir(w.Target())
		report.Clean = err == nil && targetErr == nil && len(entries) == 0 && errors.Is(remaining, fs.ErrNotExist)
		for i := range report.Receipts {
			report.Receipts[i].Clean = report.Clean
		}
		if !report.Clean {
			resultErr = errors.Join(resultErr, fmt.Errorf("owned live target cleanup failed"))
		}
		if err == nil && len(report.Receipts) > 0 {
			resultErr = errors.Join(resultErr, saveReport(w, &report))
		}
	}()
	if err := prepare(ctx, w, b, p, stage); err != nil {
		return report, err
	}
	for _, one := range list {
		if err := checkVersion(ctx, w, Binding{Tool: b.Tool, Executable: one.name, Version: one.version}, stage, one.path, p.Settings...); err != nil {
			return report, fmt.Errorf("%s: %w", one.name, err)
		}
	}
	manifest, err := os.ReadFile(filepath.Join(stage, "providers", b.Tool, "manifest.toml"))
	if err != nil {
		return report, err
	}
	unnamed, err := undeclared(manifest, b)
	if err != nil {
		return report, err
	}
	commands, err := jobCommands(stage, b)
	if err != nil {
		return report, err
	}
	build, err := w.Verified()
	if err != nil {
		return report, err
	}
	target, err = os.MkdirTemp(w.Target(), "live-")
	if err != nil {
		return report, err
	}
	// The harness copies these fixtures into a fresh folder for each assertion.
	store := filepath.Join(target, "fixtures")
	if err := os.Mkdir(store, 0o700); err != nil {
		return report, err
	}
	inputs := map[string]string{}
	for name, data := range p.Fixtures {
		inputs[name] = hash(data)
		path := filepath.Join(store, name)
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o700); err != nil {
				return report, err
			}
			continue
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, data, 0o600)); err != nil {
			return report, err
		}
	}
	programs := filepath.Join(stage, "programs")
	if err := link(programs, list); err != nil {
		return report, err
	}
	env := append(w.Environment(), "PATH="+programs, "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	hashes := maps.Clone(build.Sidecars)
	hashes[build.Executable] = build.SHA256
	for _, one := range list {
		hashes[one.path] = one.hash
	}
	if build.Core != "" {
		hashes[build.Core] = build.CoreSHA256
	}
	for name, digest := range inputs {
		if !strings.HasSuffix(name, "/") {
			hashes[filepath.Join(store, name)] = digest
		}
	}
	visible := append([]string{filepath.Dir(build.Executable), programs}, p.Settings...)
	if build.Core != "" {
		visible = append(visible, filepath.Dir(build.Core))
	}
	sandbox, err := confinement(w, visible...)
	if err != nil {
		return report, err
	}
	hashes[accountsFile(w)] = hash([]byte(accounts))
	in := harnessInput{Tool: b.Tool, Executable: build.Executable, Target: target, Sandbox: sandbox, Models: models, Timeout: timeout, Env: env, Hashes: hashes, Fixtures: inputs, Commands: commands, Cases: p.Cases}
	raw, err := json.Marshal(in)
	if err != nil {
		return report, err
	}
	for name, data := range map[string][]byte{"input.json": raw, "harness_test.go": []byte(harness)} {
		if err := os.WriteFile(filepath.Join(stage, name), data, 0o600); err != nil {
			return report, err
		}
	}
	filter := p.Filter
	if filter == "" {
		filter = "^TestDistill$"
	}
	cmd := exec.CommandContext(ctx, goPath, "test", "-mod=vendor", "-json", "-count=1", "-timeout="+runTimeout.String(), "-run", filter, "harness_test.go")
	cmd.Dir, cmd.Env = stage, w.Environment()
	events, runErr := cmd.Output()
	observed, eventErr := readEvents(bytes.NewReader(events))
	// Recheck all artifacts before credit, even if a test modified them after its last command.
	current, verifyErr := w.Verified()
	if verifyErr != nil || !reflect.DeepEqual(build, current) {
		return report, fmt.Errorf("provider artifacts changed during execution")
	}
	if err := unchanged(list); err != nil {
		return report, err
	}
	if err := errors.Join(modelsUnchanged(p, models), inputsUnchanged(p, given)); err != nil {
		return report, err
	}
	if revision, err := sourceRevision(ctx, b.Repository); err != nil || revision != build.Revision {
		return report, fmt.Errorf("source HEAD changed before credit")
	}
	if runErr != nil || eventErr != nil {
		return report, fmt.Errorf("uncached live tests failed or required tests did not execute: %w", errors.Join(runErr, eventErr))
	}
	report = compare(b, p, build, given, list[0].hash, observed)
	report.identify(list, unnamed)
	if len(report.Missing) != 0 {
		resultErr = errors.Join(resultErr, fmt.Errorf("missing or failed assertions: %s", formatMissing(report)))
	}
	return report, resultErr
}

func formatMissing(report Report) string {
	causes := map[string]string{}
	for _, r := range report.Receipts {
		if !r.Passed && r.Cause != "" {
			causes[r.Job+"/"+r.Assertion] = r.Cause
		}
	}
	parts := make([]string, len(report.Missing))
	for i, key := range report.Missing {
		if cause := causes[key]; cause != "" {
			parts[i] = fmt.Sprintf("%s (%s)", key, cause)
		} else {
			parts[i] = fmt.Sprintf("%s (no observation emitted)", key)
		}
	}
	return strings.Join(parts, ", ")
}
