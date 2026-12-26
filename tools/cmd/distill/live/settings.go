package live

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Limits holds the time limits of the tested revision in seconds. Zero keeps the default of 30 seconds and 2 minutes.
type Limits struct{ AssertionSeconds, RunSeconds int }

// The ceilings keep a slow tool provable and still end a tool that hangs.
const (
	assertionDefault, assertionCeiling = 30, 5 * 60
	runDefault, runCeiling             = 2 * 60, 30 * 60
)

func (l Limits) effective() (assertion, run time.Duration, err error) {
	if l.AssertionSeconds == 0 {
		l.AssertionSeconds = assertionDefault
	}
	if l.RunSeconds == 0 {
		l.RunSeconds = max(runDefault, l.AssertionSeconds)
	}
	if l.AssertionSeconds < 1 || l.AssertionSeconds > assertionCeiling || l.RunSeconds < l.AssertionSeconds || l.RunSeconds > runCeiling {
		return 0, 0, fmt.Errorf("time limits: use at most %d seconds for an assertion and %d for the run, which is at least one assertion", assertionCeiling, runCeiling)
	}
	return time.Duration(l.AssertionSeconds) * time.Second, time.Duration(l.RunSeconds) * time.Second, nil
}

// checkModels keeps each model apart from the fixtures and the results, so a command cannot claim to have written it.
func checkModels(models map[string]string, fixtures map[string][]byte, cases []Case) error {
	names := slices.Collect(maps.Keys(fixtures))
	for name, sum := range models {
		if _, fixture := fixtures[name]; fixture || strings.HasSuffix(name, "/") || !digest.MatchString(sum) {
			return fmt.Errorf("%q: a model needs its own file name and its SHA-256", name)
		}
		names = append(names, name)
	}
	if err := checkPaths(names); err != nil {
		return err
	}
	for _, c := range cases {
		for _, a := range c.Assertions {
			for name := range a.Expected.Files {
				if _, model := models[name]; model {
					return fmt.Errorf("%q: a model is no result", name)
				}
			}
			if err := checkPaths(slices.AppendSeq(slices.Clone(names), maps.Keys(a.Expected.Files))); err != nil {
				return err
			}
		}
	}
	return nil
}

// modelFiles finds the file of each model of the tested revision and compares its bytes with the pinned SHA-256.
// A model holds data. An executable file could be a program that no record names.
func modelFiles(p Plan) (map[string]string, error) {
	for name := range p.ModelFiles {
		if _, ok := p.Models[name]; !ok {
			return nil, fmt.Errorf("%q: the tested revision does not name this model", name)
		}
	}
	files := map[string]string{}
	for name, want := range p.Models {
		path := p.ModelFiles[name]
		info, err := os.Lstat(path)
		if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() || info.Mode()&0o111 != 0 {
			return nil, fmt.Errorf("%q: give the absolute path of a regular file that is not executable in ModelFiles", name)
		}
		if files[name], err = filepath.EvalSymlinks(path); err != nil {
			return nil, err
		}
		if got, err := fileHash(files[name]); err != nil || got != want {
			return nil, fmt.Errorf("%q: the file is not the model of the tested revision", name)
		}
	}
	return files, nil
}

// modelsUnchanged reads again the files that the provider saw. A path that now leads to another file gives no credit.
func modelsUnchanged(p Plan, seen map[string]string) error {
	if after, err := modelFiles(p); err != nil || !maps.Equal(after, seen) {
		return fmt.Errorf("a model changed during execution")
	}
	return nil
}

// inputsOf fingerprints everything that the plan gives to a command.
// No name can be used twice: a fixture and a model have a relative name, and settings and /sys have absolute names.
func inputsOf(p Plan) (map[string]string, error) {
	inputs, err := settingsOf(p)
	if err != nil {
		return nil, err
	}
	maps.Copy(inputs, p.Models)
	for name, data := range p.Fixtures {
		inputs[name] = hash(data)
	}
	if err := p.SysFS.check(pinnedPlan{Fixtures: p.Fixtures, Models: p.Models, Cases: p.Cases}); err != nil {
		return nil, err
	}
	if p.SysFS != "" {
		inputs["/sys"] = hash([]byte(p.SysFS))
	}
	return inputs, nil
}
