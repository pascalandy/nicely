package watson

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// Another program saves the frames while Watson works on the copy.
func TestDataChanged(t *testing.T) {
	dir := folder(t, two, running)
	path := filepath.Join(dir, "frames")
	fake(t, saves("frames", three)+"printf '%s' '["+first+"]' > '"+path+"'")
	call := newCall(t, "watson add", dir, "new")
	call.Flags["from"], call.Flags["to"] = "2026-12-05 09:00", "2026-12-05 10:30"
	if v := registry(t).Decide(run(t, call)); v.Lead != client.CodeDataChanged || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	holds(t, path, "["+first+"]")
}

func TestLocked(t *testing.T) {
	out := failure(newCall(t, "watson stop", ""), &client.SubjectError{Code: contract.Temporary, Subject: "x"})
	if v := registry(t).Decide(out); v.Lead != contract.Temporary || v.Exit != contract.ExitTemporary {
		t.Fatalf("got %+v", v)
	}
}

func TestStopKeepsLinkAndMode(t *testing.T) {
	dir := folder(t, two, running)
	real, link := filepath.Join(t.TempDir(), "synced"), filepath.Join(dir, "frames")
	if err := os.Rename(link, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(real, 0o640); err != nil { //nolint:gosec // The test checks that this mode stays.
		t.Fatal(err)
	}
	stopped := "[" + first + "," + second + `,[1796200000,1796203600,"web","dddd4444",[],1796203600]]`
	fake(t, saves("frames", stopped)+saves("state", "{}"))
	call := newCall(t, "watson stop", dir)
	call.Flags["at"], call.Flags["dry-run"] = "2026-12-02T09:26:40Z", "true"
	if data := succeeds(t, call); data["dry_run"] != true || data["seconds"] != int64(3600) {
		t.Fatalf("got %+v", data)
	}
	holds(t, real, two)
	holds(t, filepath.Join(dir, "state"), running)
	delete(call.Flags, "dry-run")
	succeeds(t, call)
	holds(t, real, stopped)
	holds(t, filepath.Join(dir, "state"), "{}")
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("the link is gone: %v", err)
	}
	if info, err := os.Stat(real); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("the mode changed: %v", err)
	}
}

// The folder of a first start is private, and a name that starts with a dash stays a name.
func TestNewFolder(t *testing.T) {
	folder(t, "", "")
	t.Chdir(t.TempDir())
	fake(t, `[ "$2" = -- ] && [ "$3" = -x ] && [ "$4" = +-y ] || exit 9`+"\n"+saves("state", `{"project":"-x","start":1796200000,"tags":["-y"]}`))
	call := newCall(t, "watson start", "-new", "-x")
	call.Lists["tag"] = []string{"-y"}
	if data := succeeds(t, call); data["created"] != true || data["tag_count"] != 1 {
		t.Fatalf("got %+v", data)
	}
	if info, err := os.Stat("-new"); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the folder is not private: %v", err)
	}
}

// The token of a server never reaches Watson, and --force turns off only the questions of the config.
func TestPrivateConfig(t *testing.T) {
	dir := folder(t, two, "")
	config := write(t, filepath.Join(dir, "config"), "[options]\nconfirm_new_project = true\nstop_on_start = true\n[backend]\ntoken = placeholder\n[default_tags]\nweb = a\n")
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, `while IFS= read -r line; do echo "$line"; done < "$WATSON_DIR/config" > '`+seen+"'\n"+saves("state", running))
	call := newCall(t, "watson start", dir, "web")
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	for force, want := range map[string]string{
		"false": "[options]\nconfirm_new_project = true\nstop_on_start = true\n[default_tags]\nweb = a\n",
		"true":  "[options]\nstop_on_start = true\n[default_tags]\nweb = a\n",
	} {
		call.Flags["force"], call.Flags["dry-run"] = force, "true"
		succeeds(t, call)
		holds(t, seen, want)
	}
	holds(t, config, string(before))
}

func TestText(t *testing.T) {
	dir := folder(t, two, running)
	var stdout bytes.Buffer
	show := func(path, mode, want string) {
		t.Helper()
		stdout.Reset()
		fake(t, mode)
		call := newCall(t, path, dir)
		call.JSON, call.Stdout = false, &stdout
		succeeds(t, call)
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("%s: got %q", path, stdout.String())
		}
	}
	show("watson tags", "echo qa; echo ui", "\"qa\"\n\"ui\"\n")
	show("watson status", "echo 'Project web started now'", `"web" runs since 2026-12-02T08:26:40Z`)
	report := `{"projects":[{"name":"web","time":3599.999999,"tags":[{"name":"qa","time":60.0}]}],"time":3599.999999,"timespan":{"from":"2026-12-01T00:00:00+00:00","to":"2026-12-01T23:59:59.999999+00:00"}}`
	show("watson report", "echo '"+report+"'", "2026-12-01 to 2026-12-01\n  \"web\": 1h0m0s\n    [\"qa\"] 1m0s\nTotal: 1h0m0s\n")
	show("watson aggregate", "echo '["+report+"]'", "2026-12-01: 1h0m0s\n  \"web\": 1h0m0s\n")
}

func TestCancels(t *testing.T) {
	dir := folder(t, two, running)
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+marker+"'; exec /bin/sleep 10")
	call := newCall(t, "watson stop", dir)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return handleStop(ctx, call) })
	}
}
