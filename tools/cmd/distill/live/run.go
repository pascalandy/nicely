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

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Sandbox is empty only in tests of the harness itself. Run always confines the provider.
type harnessInput struct {
	Tool, Executable, Target, Sandbox string
	Env, Visible, Scratch             []string
	Hashes, Fixtures, Commands        map[string]string
	Cases                             []Case
}

// Run uses the verified Go toolchain and only local commands of the approved tool.
func Run(ctx context.Context, w *workspace.Workspace, b Binding, p Plan) (report Report, resultErr error) {
	if err := validate(w, b, p); err != nil {
		return report, err
	}
	if err := safeLocal(b, p); err != nil {
		return report, err
	}
	if err := sandboxReady(ctx); err != nil {
		return report, err
	}
	//nolint:staticcheck // Bind the compiler to the running toolchain.
	goPath := filepath.Join(runtime.GOROOT(), "bin", "go")
	if p.Go != "" && !sameExecutable(p.Go, goPath) || p.Build.Go != "" && !sameExecutable(p.Build.Go, goPath) {
		return report, fmt.Errorf("untrusted Go toolchain")
	}
	p.Go, p.Build.Go = goPath, goPath
	program, err := filepath.EvalSymlinks(p.Program)
	if err != nil || !filepath.IsAbs(program) {
		return report, fmt.Errorf("supply the resolved upstream executable")
	}
	if err := confined(program); err != nil {
		return report, err
	}
	toolHash, err := fileHash(program)
	if err != nil {
		return report, err
	}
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
	if err := checkVersion(ctx, w, b, stage, program); err != nil {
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
	if err := os.Mkdir(programs, 0o700); err != nil {
		return report, err
	}
	if err := os.Symlink(program, filepath.Join(programs, b.Executable)); err != nil {
		return report, err
	}
	env := append(w.Environment(), "PATH="+programs, "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	hashes := maps.Clone(build.Sidecars)
	hashes[build.Executable], hashes[program] = build.SHA256, toolHash
	if build.Core != "" {
		hashes[build.Core] = build.CoreSHA256
	}
	for name, digest := range inputs {
		if !strings.HasSuffix(name, "/") {
			hashes[filepath.Join(store, name)] = digest
		}
	}
	in := harnessInput{Tool: b.Tool, Executable: build.Executable, Target: target, Sandbox: bubblewrap, Env: env, Hashes: hashes, Fixtures: inputs, Commands: commands, Cases: p.Cases}
	in.Visible = []string{filepath.Dir(build.Executable), programs}
	if build.Core != "" {
		in.Visible = append(in.Visible, filepath.Dir(build.Core))
	}
	for _, name := range []string{"home", "config", "data", "state", "cache"} {
		in.Scratch = append(in.Scratch, filepath.Join(w.Dir(), name))
	}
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
	cmd := exec.CommandContext(ctx, goPath, "test", "-mod=vendor", "-json", "-count=1", "-timeout=2m", "-run", filter, "harness_test.go")
	cmd.Dir, cmd.Env = stage, w.Environment()
	events, runErr := cmd.Output()
	observed, eventErr := readEvents(bytes.NewReader(events))
	// Recheck all artifacts before credit, even if a test modified them after its last command.
	current, verifyErr := w.Verified()
	if verifyErr != nil || !reflect.DeepEqual(build, current) {
		return report, fmt.Errorf("provider artifacts changed during execution")
	}
	after, err := fileHash(program)
	if err != nil || after != toolHash {
		return report, fmt.Errorf("upstream executable changed during execution")
	}
	if revision, err := sourceRevision(ctx, b.Repository); err != nil || revision != build.Revision {
		return report, fmt.Errorf("source HEAD changed before credit")
	}
	if runErr != nil || eventErr != nil {
		return report, fmt.Errorf("uncached live tests failed or required tests did not execute: %w", errors.Join(runErr, eventErr))
	}
	report = compare(b, p, build, inputs, toolHash, observed)
	if len(report.Missing) != 0 {
		resultErr = errors.Join(resultErr, fmt.Errorf("missing or failed assertions: %s", strings.Join(report.Missing, ", ")))
	}
	return report, resultErr
}
