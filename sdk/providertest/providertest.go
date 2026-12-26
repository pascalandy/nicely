// Package providertest is the test kit of a provider repository, as Test
// kit in contract.md defines. One test of the repository calls Run. Run
// checks the links between the manifest, the skill, the scenarios, the
// spec, and the Nicely versions. It installs the real ncly-<slug> and
// the ncly of go tool ncly in scratch folders.
// It runs manifest examples there, then the scenarios of testdata/script/.
// Coverage requires a checked JSON answer or a completed success with a declared text result.
//
// A scenario runs the provider through the commands that the kit adds, so
// that the kit checks each answer against the schema of its command:
//
//	ncly <arg>...                 runs ncly, which exits 0, or not 0 after !
//	ncly-<slug> <arg>...          runs the provider directly, the same way
//	exits <code> <command> <arg>  runs a command, these two included, and checks its exact exit code
//	signal INT|TERM <marker> <command> <arg>  checks the host's signal exit and answer
//	survives <file>...           requires finished files before and after the next signal
//	appears <marker> <path> <command> <arg>  requires a failure that keeps a new file
//	protect <path>...            selects paths that refuses and the next signal or appears keep
//	refuses <code> <command> <arg>  checks the same refusal in a dry run and a run
//	predicts <command> <arg>...  checks that a dry run predicts the publication of its run
//	reads [-case <case>] [-limit <id>] [-private <text>]... <output> <reference> <bad> <reader> [<arg>...]
//	                              reads the output with an independent reader, as Acceptance cases defines
//	keeps <exit> <command> <arg>  checks the exact exit, the protected paths, and the children of any call
//	holds <marker> <path> <command> <arg>  checks the public path while the worker waits, then the commit
//	without <operation> <check> <arg>  runs refuses, predicts, appears, or keeps without that operation, on Linux
//	grant <service>               grants the key of a declared service to the provider
//	fake <name>                   puts the fake child in $WORK/bin as name
//
// The rules of its code:
//   - No case reads the user's keychain, HOME, or XDG folders, or finds the
//     user's providers. Each scenario gets an owned scratch run of
//     providerrepo.NewOwnedRun. It has a scratch HOME, TMPDIR, and XDG
//     folders, and a PATH without the folders that hold an ncly-* file. Each service that the manifest declares gets the sentinel key
//     sentinel-<service> in its variable, so ncly never reads the keychain
//     for it. On Linux, D-Bus names no bus, so a read that a scenario forces
//     finds no keychain
//   - No code of the kit reads the environment of the caller as a whole.
//     The analyzer callerenv refuses os.Environ here
//   - The kit imports no package of core's internal/, which a provider
//     repository cannot import either
//   - The kit builds every program that it runs from Go source: the
//     provider, ncly, and the fake child of the fake/ folder. On Linux, it
//     also builds the guard of the guard/ folder
//   - The kit copies each program to where it runs, and never makes a hard
//     link. macOS checks a new program at its first start through one name
//     of its file. A scenario deletes its names when it ends. A check through
//     such a name fails, and macOS kills the start with exit 137. See #371
//   - Each failure names its file, the missing link, and its fix
package providertest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providerrepo"
	"github.com/rogpeppe/go-internal/testscript"
)

// Run tests the provider repository that holds the current folder, whose
// provider is e. It reports each broken link, then runs each scenario as a
// subtest of t.
//
//	func TestExtension(t *testing.T) { providertest.Run(t, Provider) }
func Run(t *testing.T, e provider.Provider) {
	t.Helper()
	if err := provider.Check(e); err != nil {
		t.Fatalf("provider.Check: %v. Fix the provider until provider.Check accepts it", err)
	}
	k, err := load(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range k.links() {
		t.Error(problem)
	}
	k.build(t)
	examples := *k
	examples.Coverage = k.fresh()
	examples.RunExamples(t, filepath.Join(k.root, "testdata", "examples.txtar"), testscript.Params{
		RequireUniqueNames: true,
		Setup:              examples.setup,
		Cmds:               examples.commands(),
	})
	// testscript starts parallel subtests. Cleanup runs after all scenarios finish.
	t.Cleanup(func() { k.reportCoverage(t) })
	if err := k.checkInstallOrder(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := k.checkInstallLifecycle(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	runScripts(t, testscript.Params{
		Dir:                filepath.Join(k.root, "testdata", "script"),
		RequireUniqueNames: true,
		Setup:              k.setup,
		Cmds:               k.commands(),
	})
}

// runScripts runs the scenarios in a root of its own and deletes it when they
// end. testscript leaves its root behind when -run selects some scenarios. A
// caller that names a WorkdirRoot keeps it.
func runScripts(t *testing.T, params testscript.Params) {
	t.Helper()
	if params.WorkdirRoot != "" {
		testscript.Run(t, params)
		return
	}
	root, err := os.MkdirTemp(os.Getenv("GOTMPDIR"), "go-test-script")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// A scenario that failed can leave a folder locked. The walk calls back before it reads a folder.
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				_ = os.Chmod(path, 0o700)
			}
			return nil
		})
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	params.WorkdirRoot = root
	testscript.Run(t, params)
}

// kit is what Run knows of one provider repository.
type kit struct {
	*Coverage
	ext provider.Provider
	// root is the folder of the repository's go.mod.
	root string
	// spec is the same spec.md snapshot that links and reads validate.
	spec string
	// bin holds ncly, which go tool ncly built.
	bin string
	// built is the ncly-<slug> that go build made, and fake the fake
	// child.
	built, fake string
	// publications and reasons are the tables of ## Publication of spec.md.
	publications []publication
	reasons      []reason
	// outputs are the Output cases that ## Case matrix of spec.md names,
	// and acceptance what reads records of them.
	outputs    []outputCase
	acceptance *acceptance
}

func load(e provider.Provider) (*kit, error) {
	coverage, err := NewCoverage(e)
	if err != nil {
		return nil, err
	}
	gomod, err := goCommand("", "env", "GOMOD")
	if err == nil && (gomod == "" || gomod == os.DevNull) {
		err = errors.New("go test runs outside a Go module. Fix: run it in the provider repository, whose go.mod pins Nicely")
	}
	if err != nil {
		return nil, err
	}
	return &kit{Coverage: coverage, ext: e, root: filepath.Dir(gomod), acceptance: &acceptance{called: map[*testscript.TestScript]bool{}, proved: map[string]bool{}}}, nil
}

// setup installs the provider in a scenario's scratch folders and registers cleanup.
func (k *kit) setup(env *testscript.Env) error {
	if err := k.installScratch(env); err != nil {
		return err
	}
	providers := filepath.Dir(k.installed(env.Getenv))
	env.Defer(func() {
		if err := k.uninstall(providers); err != nil {
			env.T().Fatal(err)
		}
	})
	return nil
}

// installScratch gives an install its owned scratch run, sentinel keys, and
// provider. The run keeps only the coverage settings of the caller.
// It publishes the executable last, after the sidecars that Export writes.
func (k *kit) installScratch(env *testscript.Env) error {
	work := env.WorkDir
	run, err := providerrepo.NewOwnedRun(work, providerrepo.Profile{
		Scratch: true,
		Path:    []string{filepath.Join(work, "bin"), k.bin},
		Keep:    []string{"GOCOVERDIR", "GORACE"},
	})
	if err != nil {
		return err
	}
	for _, entry := range run.Env {
		name, value, _ := strings.Cut(entry, "=")
		env.Setenv(name, value)
	}
	for _, service := range k.services() {
		env.Setenv(strings.ToUpper(service)+"_API_KEY", "sentinel-"+service)
	}
	providers := filepath.Dir(k.installed(env.Getenv))
	if err := os.MkdirAll(filepath.Join(work, "bin"), 0o755); err != nil {
		return err
	}
	return k.install(providers)
}

// installed returns the path of ncly-<slug> in the extensions folder of
// the scenario's data folder, where discovery finds it first.
func (k *kit) installed(getenv func(string) string) string {
	return filepath.Join(getenv("XDG_DATA_HOME"), "nicely", "extensions", "ncly-"+k.manifest.Slug())
}

// services returns each service whose key a command declares, sorted.
func (k *kit) services() []string {
	var services []string
	for _, c := range k.manifest.Commands {
		services = append(services, c.Requires.Keys...)
	}
	slices.Sort(services)
	return slices.Compact(services)
}
