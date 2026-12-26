package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// needSandbox skips a test that starts a confined program where bubblewrap cannot confine one, such as macOS.
func needSandbox(t *testing.T) {
	t.Helper()
	if sandboxReady(t.Context()) != nil {
		t.Skip("bubblewrap cannot confine a command on this system")
	}
}

// The fake provider reports what it can reach: a file outside its folder, the network and another folder.
const prober = `#!/bin/sh
outside=true; printf x 2>/dev/null > "$3" || outside=false
other=true; ls "$4" >/dev/null 2>&1 || other=false
echo "{\"ok\":true,\"contract_version\":1,\"outside\":$outside,\"other\":$other,\"interfaces\":$(grep -c -v -e lo: -e '|' /proc/net/dev)}"
`

func confine(t *testing.T, w *workspace.Workspace, visible ...string) []string {
	t.Helper()
	args, err := confinement(w, visible...)
	must(t, err)
	return args
}

func TestHarnessSandbox(t *testing.T) {
	needSandbox(t)
	w, err := workspace.Create(testutil.TempDir(t), "first")
	must(t, err)
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	for _, confined := range []bool{true, false} {
		dir, other := t.TempDir(), t.TempDir()
		var sandbox []string
		if confined {
			sandbox = confine(t, w, dir)
		}
		provider, outside := filepath.Join(dir, "ncly-qpdf"), filepath.Join(other, "outside.txt")
		put(t, provider, prober)
		must(t, os.Chmod(provider, 0o700))
		put(t, provider+".toml", string(manifest))
		put(t, filepath.Join(dir, "fixtures/two.pdf"), "fixture")
		a := Assertion{Job: "job", ID: "reach", Args: []string{"rewrite", "two.pdf", outside, other, "--json"}}
		a.Expected = Outcome{Fields: map[string]any{"outside": false, "other": false, "interfaces": float64(0)}, Files: map[string]File{"two.pdf": {Exists: true, Same: true}}}
		in := harnessInput{Timeout: 30 * time.Second, Tool: "qpdf", Executable: provider, Target: dir, Sandbox: sandbox, Fixtures: map[string]string{"two.pdf": hash([]byte("fixture"))}, Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}}
		input, err := json.Marshal(in)
		must(t, err)
		put(t, filepath.Join(dir, "input.json"), string(input))
		put(t, filepath.Join(dir, "harness_test.go"), harness)
		cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
		cmd.Dir = repo
		raw, runErr := cmd.Output()
		events, err := readEvents(bytes.NewReader(raw))
		if runErr != nil || err != nil {
			t.Fatalf("%v, %v: %s", runErr, err, raw)
		}
		got := events["TestDistill/case"][0].Observed
		_, statErr := os.Stat(outside)
		held := matches(got, a.Expected) && os.IsNotExist(statErr)
		// Without the sandbox, the same provider reaches the file and the folder.
		if held != confined {
			t.Fatalf("sandbox %v: observed %+v, outside file: %v", sandbox, got, statErr)
		}
	}
}

func TestJobCommands(t *testing.T) {
	head := "format_version=1\ncontract_version=1\nskill='" + strings.Repeat("a", 40) + "'\nselection_sha256='" + strings.Repeat("b", 64) + "'\n"
	row := func(id, more string) string {
		return "[[jobs]]\nid='" + id + "'\nsource='flac'\nowner='author'\nstatus='implemented'\nwave=1\n" + more
	}
	command, internal := row("convert", "class='command'\ncommand='flac convert'\n"), row("quiet", "class='internal'\nuse='silence'\nflags=['--silent']\n")
	b := Binding{Tool: "flac", Required: map[string][]string{"convert": {"convert"}, "quiet": {"quiet"}}}
	for name, progress := range map[string]string{"bound": head + command + internal, "no-row": head + command, "no-command": head + row("convert", "class='command'\n") + internal, "absent": ""} {
		stage := t.TempDir()
		if progress != "" {
			put(t, filepath.Join(stage, "providers/flac/progress.toml"), progress)
		}
		got, err := jobCommands(stage, b)
		if name != "bound" {
			if err == nil {
				t.Errorf("%s: accepted %v", name, got)
			}
			continue
		}
		must(t, err)
		if len(got) != 1 || got["convert"] != "flac convert" {
			t.Errorf("bound: %v", got)
		}
	}
}

func TestPinnedPlan(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	git := func(args ...string) {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir, cmd.Env = repo, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_NOSYSTEM=1"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-q")
	put(t, filepath.Join(repo, "providers/flac/live.json"), `{"Settings":["/etc/java-openjdk"],"SysFS":"hw","Fixtures":{"hw/value":"MQ==","in.wav":"UklGRg=="},"Cases":[{"ID":"convert","Assertions":[{"Job":"convert","ID":"convert","Args":["convert","in.wav","--json"],"Expected":{"Exit":0}}]}]}`)
	put(t, filepath.Join(repo, "providers/lame/live.json"), `{"Cases":[],"Build":{"Revision":"x"}}`)
	git("add", ".")
	git("commit", "-qm", "fixture")
	rev, err := sourceRevision(t.Context(), repo)
	must(t, err)
	p := Plan{Program: "/usr/bin/flac"}
	p.Build.Revision = rev
	must(t, PinnedPlan(t.Context(), repo, "flac", &p))
	if len(p.Cases) != 1 || string(p.Fixtures["in.wav"]) != "RIFF" || p.Program != "/usr/bin/flac" || len(p.Settings) != 1 {
		t.Fatalf("lost the pinned plan: %+v", p)
	}
	// The plan of the working tree gives no case: only the tested revision does.
	put(t, filepath.Join(repo, "providers/flac/live.json"), `{"Cases":[]}`)
	fresh := Plan{}
	fresh.Build.Revision = rev
	must(t, PinnedPlan(t.Context(), repo, "flac", &fresh))
	if len(fresh.Cases) != 1 || fresh.SysFS != "hw" {
		t.Fatal("read the working tree")
	}
	// One committed plan serves a smaller selection. An added assertion of a selected job stays.
	cases := []Case{{ID: "a", Assertions: []Assertion{{Job: "convert", ID: "convert"}, {Job: "decode", ID: "decode"}}}, {ID: "b", Assertions: []Assertion{{Job: "decode", ID: "raw"}}}, {ID: "c", Assertions: []Assertion{{Job: "convert", ID: "extra"}}}}
	scoped := Scoped(cases, map[string][]string{"convert": {"convert"}})
	if len(scoped) != 2 || len(scoped[0].Assertions) != 1 || scoped[0].Assertions[0].Job != "convert" || scoped[1].Assertions[0].ID != "extra" || len(cases[0].Assertions) != 2 {
		t.Fatalf("wrong scope: %+v", scoped)
	}
	for path, inside := range map[string]bool{"/usr/bin/flac": true, "/usr/local/bin/flac": true, "/opt/tool/bin/flac": false, "/usr/../opt/flac": false, "/usrx/flac": false} {
		if (confined(path) == nil) != inside {
			t.Errorf("%s: confined = %v", path, !inside)
		}
	}
	for name, tool := range map[string]string{"own-cases": "flac", "own-models": "flac", "own-settings": "flac", "own-sys": "flac", "own-limits": "flac", "unknown-field": "lame", "absent": "speex", "unsafe": "../flac", "revision": "flac"} {
		bad := Plan{}
		bad.Build.Revision = rev
		switch name {
		case "own-cases":
			bad.Cases = p.Cases
		case "own-models":
			bad.Models = map[string]string{"m.bin": strings.Repeat("a", 64)}
		case "own-sys":
			bad.SysFS = "hw"
		case "own-settings":
			bad.Settings = []string{"/etc/java-openjdk"}
		case "own-limits":
			bad.Limits.RunSeconds = 60
		case "revision":
			bad.Build.Revision = "HEAD"
		}
		if PinnedPlan(t.Context(), repo, tool, &bad) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
