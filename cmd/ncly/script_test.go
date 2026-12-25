package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/agent"
	"github.com/pascalandy/nicely/providers/taskwarrior"
	"github.com/pascalandy/nicely/providers/transcript"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
	"github.com/pascalandy/nicely/sdk/runner"
	hello "github.com/pascalandy/nicely/testdata/providers/hello"
	"github.com/pascalandy/nicely/testdata/providers/keyed"
	convert "github.com/pascalandy/nicely/testdata/providers/video-convert"
	subtitle "github.com/pascalandy/nicely/testdata/providers/video-subtitle"
	"github.com/rogpeppe/go-internal/testscript"
)

func TestMain(m *testing.M) {
	// Every command of the test binary refuses a plural message sent through Printer.T.
	i18n.PluralGuard = true
	testscript.Main(m, map[string]func(){
		"ncly":       testNcly,
		"closedpipe": closedPipe,
		"exitcode":   exitCode,
		"pgroup":     pgroup,
		"pty":        ptyRun,
		"ptystart":   ptyStart,
		"ttyin":      ttyinRun,
		// codes lists the registry of sdk/contract, one code per line,
		// because no command of ncly lists its codes.
		"codes":                   printCodes,
		"holdlock":                holdLock,
		"hello-external":          func() { shortCleanup(); provider.Main(hello.Provider) },
		"keyed-external":          func() { shortCleanup(); provider.Main(keyed.Provider) },
		"video-convert-external":  func() { provider.Main(convert.Provider) },
		"video-subtitle-external": func() { provider.Main(subtitle.Provider) },
		"agent-external": func() {
			shortCleanup()
			record.Boundary = boundaryHook(os.Getenv("NCLY_TEST_BOUNDARY"))
			if name := os.Getenv("NCLY_TEST_TIMEOUT_AT"); name != "" {
				agent.WithTimeout = timeoutAt(name)
			}
			agent.WithTimeout = noteSignal(agent.WithTimeout)
			provider.Main(agent.Provider)
		},
		"taskwarrior-external": func() {
			shortCleanup()
			record.Boundary = boundaryHook(os.Getenv("NCLY_TEST_BOUNDARY"))
			provider.Main(taskwarrior.Provider)
		},
		"transcript-external": transcriptExternal,
		// ncly-bundled is ncly with the hello fixture bundled. It starts the
		// fixture as itself under the name ncly-hello, which reaches the
		// fixture through the routing of run, as in a release.
		"ncly-bundled": testBundled,
		"ncly-hello":   testBundled,
		// ncly-skill is ncly started under the name of its bundled skill
		// provider, as core starts it.
		"ncly-skill": testNcly,
	})
}

func testBundled() {
	shortCleanup()
	useTestKeychain()
	os.Exit(run([]provider.Provider{hello.Provider}))
}

// fixtures holds the Go providers that scenarios install as external ones,
// by domain. They are the fixtures of testdata/providers/, and agent, taskwarrior,
// and transcript of providers/, which just install installs the same way. The
// setup of their own scenarios installs each one in the data folder.
var fixtures = map[string]provider.Provider{
	"hello": hello.Provider, "keyed": keyed.Provider, "agent": agent.Provider, "transcript": transcript.Provider,
	"taskwarrior": taskwarrior.Provider, "video-convert": convert.Provider, "video-subtitle": subtitle.Provider,
}

// testNcly runs ncly with a short cleanup and the test keychain.
func testNcly() {
	shortCleanup()
	useTestKeychain()
	main()
}

// shortCleanup gives cleanup 4 seconds instead of 15, so that a scenario
// reaches the SIGKILL of cleanup quickly. The drain limit keeps its 2
// seconds, so the scenarios still tell the two clocks apart. A scenario that
// ends a wait with NCLY_TEST_STOP_AT keeps the 15 seconds.
func shortCleanup() {
	if name := os.Getenv("NCLY_TEST_STOP_AT"); name != "" {
		runner.ForceStopAfter = stopAt(name)
		return
	}
	runner.Cleanup = 4 * time.Second
}

// TestScripts runs core's scenarios, then those of each provider and of
// each fixture provider, which keep theirs in their own folder.
func TestScripts(t *testing.T) {
	core, others := scriptDirs(filepath.Join("..", ".."))
	t.Run("core", func(t *testing.T) { runScripts(t, core, setupHome) })
	for _, dir := range others {
		domain := filepath.Base(filepath.Dir(filepath.Dir(dir)))
		t.Run(domain, func(t *testing.T) {
			runScripts(t, dir, func(env *testscript.Env) error {
				if domain == "transcript" {
					if err := setupTranscript(env); err != nil {
						return err
					}
				}
				if err := setupHome(env); err != nil {
					return err
				}
				if e, isFixture := fixtures[domain]; isFixture {
					return install(env.WorkDir, env.Setenv, domain, e)
				}
				return nil
			})
		})
	}
}

func runScripts(t *testing.T, dir string, setup func(*testscript.Env) error) {
	setup = setupCoverage(t, dir, setup)
	// testscript leaves its own root behind when -run selects some scenarios.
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
	testscript.Run(t, testscript.Params{
		WorkdirRoot:         root,
		Dir:                 dir,
		RequireExplicitExec: true,
		RequireUniqueNames:  true,
		Setup:               setup,
		Condition:           condition,
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"exits":     cmdExits,
			"signal":    kitCommand("signal"),
			"refuses":   kitCommand("refuses"),
			"protect":   kitCommand("protect"),
			"survives":  kitCommand("survives"),
			"answer":    cmdAnswer,
			"snapshot":  cmdSnapshot,
			"unchanged": cmdUnchanged,
			"pseudo":    cmdPseudo,
			"plain":     cmdPlain,
			"waitfile":  cmdWaitfile,
			"gone":      cmdGone,
			"term":      cmdTerm,
			"install":   cmdInstall,
			"onlyncly":  cmdOnlyncly,
			"agree":     cmdAgree,
			"schema":    cmdSchema,
			"mentions":  cmdMentions,
		},
	})
}

// cmdInstall installs a Go fixture in the data folder, as the setup of the
// fixture's own scenarios does: install <domain>
func cmdInstall(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: install <domain>")
	}
	e, isFixture := fixtures[args[0]]
	if !isFixture {
		ts.Fatalf("install: no fixture %q", args[0])
	}
	ts.Check(install(ts.Getenv("WORK"), ts.Setenv, args[0], e))
}

// cmdOnlyncly keeps in PATH only ncly, the listed commands of the test
// binary, and the fixtures of $WORK/bin when the scenario has that folder.
// So the other commands of the test binary, such as ncly-hello, are no
// providers: onlyncly [command...], such as onlyncly exitcode. It links each
// command into $WORK/nbin, which a scenario may name in a PATH of its own,
// after $WORK/bin. A program of the system is then reachable only by its
// absolute path, such as /usr/bin/sed, as the fixtures name it.
func cmdOnlyncly(ts *testscript.TestScript, neg bool, args []string) {
	if neg {
		ts.Fatalf("usage: onlyncly [command...]")
	}
	var commands string
	for _, dir := range filepath.SplitList(ts.Getenv("PATH")) {
		if info, err := os.Stat(filepath.Join(dir, "ncly")); err == nil && !info.IsDir() {
			commands = dir
			break
		}
	}
	if commands == "" {
		ts.Fatalf("onlyncly: no ncly in PATH")
	}
	work := ts.Getenv("WORK")
	nbin := filepath.Join(work, "nbin")
	ts.Check(os.Mkdir(nbin, 0o755))
	for _, name := range append([]string{"ncly"}, args...) {
		program := filepath.Join(commands, name)
		if _, err := os.Stat(program); err != nil || strings.HasPrefix(name, "ncly-") {
			ts.Fatalf("onlyncly: %s is no command of the test binary that onlyncly keeps", name)
		}
		ts.Check(os.Symlink(program, filepath.Join(nbin, name)))
	}
	path := nbin
	if info, err := os.Stat(filepath.Join(work, "bin")); err == nil && info.IsDir() {
		path = filepath.Join(work, "bin") + string(filepath.ListSeparator) + nbin
	}
	ts.Setenv("PATH", path)
}

// install puts a Go provider in the data folder as an external one. It
// writes the script ncly-<domain> that runs it, with its manifest, catalogs,
// and skill beside it. The script appends its domain to $WORK/external.log, then runs
// the test binary under the name <domain>-external, so the fixture runs as
// an external provider. DATA names the folder.
func install(work string, setenv func(name, value string), domain string, e provider.Provider) error {
	dir := filepath.Join(work, ".local", "share", "nicely", "extensions")
	executable := filepath.Join(dir, "ncly-"+domain)
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = provider.Export(e, dir)
	}
	if err == nil {
		script := "#!/bin/sh\necho " + domain + " >> \"$WORK/external.log\"\nexec " + domain + "-external \"$@\"\n"
		err = os.WriteFile(executable, []byte(script), 0o755)
	}
	setenv("DATA", dir)
	return err
}

// setupHome points HOME and the XDG folders at $WORK, so ncly never touches
// the host's own config, data, state, or cache.
func setupHome(env *testscript.Env) error {
	home := env.WorkDir
	env.Setenv("HOME", home)
	env.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	env.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	env.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	env.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	return nil
}

// condition answers [bash-completion], which holds when the bash-completion
// package is installed, as the generated bash script needs it.
func condition(cond string) (bool, error) {
	if cond != "bash-completion" {
		return false, fmt.Errorf("unknown condition %q", cond)
	}
	for _, path := range []string{
		"/usr/share/bash-completion/bash_completion",
		"/opt/homebrew/share/bash-completion/bash_completion",
	} {
		if _, err := os.Stat(path); err == nil {
			return true, nil
		}
	}
	return false, nil
}
