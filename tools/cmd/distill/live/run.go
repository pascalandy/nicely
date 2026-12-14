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
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

type harnessInput struct {
	Executable, Target string
	Env                []string
	Hashes             map[string]string
	Cases              []Case
}

// Run uses the verified Go toolchain and only local, approved qpdf actions.
func Run(ctx context.Context, w *workspace.Workspace, b Binding, p Plan) (report Report, resultErr error) {
	if err := validate(w, b, p); err != nil {
		return report, err
	}
	if err := safeLocal(b, p); err != nil {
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
	toolHash, err := fileHash(program)
	if err != nil {
		return report, err
	}
	probe := exec.CommandContext(ctx, program, "--version")
	probe.Dir, probe.Env = w.Target(), w.Environment()
	version, err := probe.Output()
	words := strings.Fields(string(version))
	if err != nil || len(words) < 3 || !slices.Equal(words[:3], []string{b.Executable, "version", b.Version}) {
		return report, fmt.Errorf("upstream version differs from the approved inventory")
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
	build, err := w.Verified()
	if err != nil {
		return report, err
	}
	target, err = os.MkdirTemp(w.Target(), "live-")
	if err != nil {
		return report, err
	}
	inputs := map[string]string{}
	for name, data := range p.Fixtures {
		path := filepath.Join(target, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return report, err
		}
		inputs[name] = hash(data)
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
		hashes[filepath.Join(target, name)] = digest
	}
	raw, err := json.Marshal(harnessInput{build.Executable, target, env, hashes, p.Cases})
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
