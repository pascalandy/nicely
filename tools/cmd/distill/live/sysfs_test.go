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

// Each plan names something that the command would see only at /sys, or a key that the docs do not know.
func TestSysFSNames(t *testing.T) {
	const good = `{"Fixtures":{"hw/a":"","in/a":""},"SysFS":"hw"`
	for plan, refused := range map[string]bool{
		good + `}`: false,
		good + `,"Models":{"in/m":"x","hw2/m":"x"},"Cases":[{"Assertions":[{"Expected":{"Files":{"in/a":{},"hw2/":{},"out":{}}}}]}]}`: false,
		good + `,"Models":{"hw/m":"x"}}`:                                            true,
		good + `,"Cases":[{"Assertions":[{"Expected":{"Files":{"hw/a":{}}}}]}]}`:    true,
		good + `,"Cases":[{"Assertions":[{"Expected":{"Files":{"hw/none":{}}}}]}]}`: true,
		good + `,"Cases":[{"Assertions":[{"Expected":{"Files":{"hw/":{}}}}]}]}`:     true,
		`{"Fixtures":{"hw/a":""},"sysfs":"hw"}`:                                     true,
		`{"Fixtures":{"hw/a":""},"SYSFS":"hw"}`:                                     true,
	} {
		_, err := decodePlan([]byte(plan))
		if (err != nil) != refused || err != nil && !strings.Contains(err.Error(), "SysFS") {
			t.Errorf("%s: %v", plan, err)
		}
	}
	hidden := []Case{{Assertions: []Assertion{{Expected: Outcome{Files: map[string]File{"hw/a": {}}}}}}}
	if _, err := inputsOf(Plan{Fixtures: map[string][]byte{"hw/a": nil}, SysFS: "hw", Cases: hidden}); err == nil {
		t.Error("a receipt accepts an expected file that no command can see")
	}
	for _, name := range []string{"..", ".", "a/b"} {
		if _, err := sysFolder(name).mount(nil, t.TempDir(), nil); err == nil {
			t.Errorf("mounted %q", name)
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
