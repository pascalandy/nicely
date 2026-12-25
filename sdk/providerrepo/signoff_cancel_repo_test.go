package providerrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// cancelRepo is the repository that a canceled signoff checks, in its caller folder.
type cancelRepo struct {
	dir, caller, git, sha string
	env                   []string
}

// cancelRepository writes the repository with its fake tools, and commits a change of tools/cmd/probe.
func cancelRepository(t *testing.T, source, bin, mode string) cancelRepo {
	t.Helper()
	dir := cancelCanonical(t, t.TempDir())
	caller := filepath.Join(dir, "caller")
	for _, name := range []string{"bin", "events", "cache", "caller/scripts", "caller/tools/cmd/probe", "caller/testdata/providers/standalone", "caller/testdata/providers/standalone-named"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(cancelEnv(), "NCLY_SIGNOFF_CANCEL_ROOT="+dir, "NCLY_SIGNOFF_CANCEL_MODE="+mode,
		"NCLY_SIGNOFF_CANCEL_HELPER="+filepath.Join(bin, "helper"), "NCLY_SIGNOFF_CANCEL_GIT="+git,
		"NCLY_SIGNOFF_CANCEL_BIN="+bin, "PATH="+filepath.Join(dir, "bin")+":"+os.Getenv("PATH"), "XDG_CACHE_HOME="+filepath.Join(dir, "cache"))
	for _, tool := range []string{"go", "git", "gh"} {
		cancelWrite(t, filepath.Join(dir, "bin", tool), "#!/bin/sh\nexec \"$NCLY_SIGNOFF_CANCEL_HELPER\" -test.run='^TestSignoffCancelHelper$' -- "+tool+" \"$@\"\n")
	}
	cancelWrite(t, filepath.Join(dir, "bin", "checker-entry"), `#!/bin/sh
set -eu
events="$NCLY_SIGNOFF_CANCEL_ROOT/events"
echo "$$" >"$events/checker.pid"
pwd -P >"$events/checker.cwd"
git rev-parse HEAD >"$events/checker.sha"
if git symbolic-ref --quiet HEAD; then exit 95; fi
exec "$NCLY_SIGNOFF_CANCEL_BIN/checker" "$@"
`)
	cancelWrite(t, filepath.Join(caller, "scripts/signoff.sh"), string(cancelRead(t, filepath.Join(source, "scripts/signoff.sh"))))
	// The checker reads the packages of the race detector from this script.
	cancelWrite(t, filepath.Join(caller, "scripts/test.sh"), "echo example.com/cancel\n")
	cancelWrite(t, filepath.Join(caller, "justfile"), `signoff:
    @echo "$$" >"$NCLY_SIGNOFF_CANCEL_ROOT/events/owner.pid"; exec bash scripts/signoff.sh

check:
    @exec "$NCLY_SIGNOFF_CANCEL_ROOT/bin/checker-entry" --root . --base base --head "$(git rev-parse HEAD)" --phase code
`)
	for _, module := range []string{"", "tools", "testdata/providers/standalone", "testdata/providers/standalone-named"} {
		cancelWrite(t, filepath.Join(caller, module, "go.mod"), "module example.com/cancel"+strings.ReplaceAll(module, "/", "-")+"\n\ngo 1.27.0\n")
	}
	for _, name := range []string{"root.go", "testdata/providers/standalone/fixture.go", "testdata/providers/standalone-named/fixture.go"} {
		cancelWrite(t, filepath.Join(caller, name), "package fixture\n")
	}
	probe := filepath.Join(caller, "tools/cmd/probe/main.go")
	cancelWrite(t, probe, "package main\nconst value = 1\nfunc main() {}\n")
	cancelCommand(t, caller, nil, git, "init", "-q")
	for _, setting := range [][2]string{{"user.name", "Signoff fixture"}, {"user.email", "test@example.com"}, {"core.hooksPath", "/dev/null"}, {"commit.gpgsign", "false"}} {
		cancelCommand(t, caller, nil, git, "config", setting[0], setting[1])
	}
	cancelCommand(t, caller, nil, git, "add", ".")
	cancelCommand(t, caller, nil, git, "commit", "-qm", "base")
	cancelCommand(t, caller, nil, git, "tag", "base")
	cancelWrite(t, probe, "package main\nconst value = 2\nfunc main() {}\n")
	cancelCommand(t, caller, nil, git, "add", ".")
	cancelCommand(t, caller, nil, git, "commit", "-qm", "changed probe")
	sha := strings.TrimSpace(cancelCommand(t, caller, nil, git, "rev-parse", "HEAD"))
	return cancelRepo{dir: dir, caller: caller, git: git, sha: sha, env: env}
}
