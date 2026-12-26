package live

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestSysFSPlan(t *testing.T) {
	for _, field := range []string{`""`, "null", `"missing"`, `"file"`, `"empty"`, `"/sys"`, `".."`, `"hw/"`, `"hw/sub"`, `"hw","SysFS":"hw"`, `"hw","sysfs":"hw"`} {
		_, err := decodePlan([]byte(`{"Fixtures":{"hw/sub/a":"","empty/":"","file":""},"SysFS":` + field + `}`))
		if err == nil || !strings.Contains(err.Error(), "SysFS") {
			t.Errorf("SysFS %s: %v", field, err)
		}
	}
}

func TestSysFSSandbox(t *testing.T) {
	needSandbox(t)
	w, err := workspace.Create(testutil.TempDir(t), "first")
	must(t, err)
	store, dir := filepath.Join(w.Target(), "fixtures"), filepath.Join(w.Target(), "run-1")
	must(t, os.Mkdir(dir, 0o700))
	put(t, filepath.Join(store, "hw/class/value"), "73")
	inputs := map[string]string{"hw/class/value": hash([]byte("73")), "hw/": hash(nil), "hw2/a": hash(nil)}
	run := func(args []string, script string) {
		t.Helper()
		args = append(args, "--bind", dir, dir, "--chdir", dir, "--", "/usr/bin/sh", "-ec", script)
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
		cmd.Env = []string{"PATH=/usr/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	args, err := sysFolder("").mount(confine(t, w), store, inputs)
	must(t, err)
	run(args, `test ! -e /sys`)
	if len(inputs) != 3 {
		t.Fatal("lost ordinary fixtures")
	}
	args, err = sysFolder("hw").mount(confine(t, w), store, inputs)
	must(t, err)
	if len(inputs) != 1 || inputs["hw2/a"] == "" {
		t.Fatalf("writable fixtures: %v", inputs)
	}
	run(args, `test "$(ls /sys)" = class
 test ! -e ../fixtures
 mkdir -p hw/class
 echo fake > hw/class/value
 if echo x > /sys/class/value; then exit 1; fi
 if touch /sys/new; then exit 2; fi
 test "$(cat /sys/class/value)" = 73`)
	run(args, `test "$(cat /sys/class/value)" = 73`)
	must(t, os.Link(filepath.Join(store, "hw/class/value"), filepath.Join(dir, "alias")))
	if _, err := sysFolder("hw").mount(nil, store, nil); err == nil {
		t.Error("accepted a hard link")
	}
	for _, name := range []string{"other/class/link", "alias"} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(store, name)), 0o700))
		must(t, os.Symlink("/sys", filepath.Join(store, name)))
		if _, err := sysFolder(strings.Split(name, "/")[0]).mount(nil, store, nil); err == nil {
			t.Errorf("accepted link %s", name)
		}
	}
}
