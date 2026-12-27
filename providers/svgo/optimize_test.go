package svgo

import (
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/svgo/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestConflict(t *testing.T) {
	for _, tc := range []struct {
		name            string
		force, occupied bool
		want            contract.Verdict
	}{
		{"create", false, false, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}},
		{"force-create", true, false, contract.Verdict{Lead: client.Conflict, Exit: 1}},
		{"replace", true, true, contract.Verdict{Lead: client.Conflict, Exit: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dest := dir + "/out.svg"
			if tc.occupied {
				writeFile(t, dest, "old")
			}
			tool(t, "echo run >> '"+dir+"/runs'; echo competitor > '"+dest+"'; echo '<svg/>'")
			c := newCall(t, "optimize", nil, writeFile(t, dir+"/a.svg", "<svg/>"), dest)
			if tc.force {
				c.Flags["force"] = "true"
			}
			o := write(t.Context(), c)
			if got := registry(t).Decide(o); got.Lead != tc.want.Lead || got.Exit != tc.want.Exit {
				t.Errorf("%+v", o)
			}
			checkFile(t, dest, "competitor\n")
			checkFile(t, dir+"/runs", "run\n")
			checkCount(t, dir, 3)
		})
	}
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("%s: %q, %v", path, b, err)
	}
}

func checkCount(t *testing.T, dir string, n int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != n {
		t.Fatalf("%s: %v, %v", dir, entries, err)
	}
}

func TestDestinations(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/a.svg", "<svg/>")
	dest := writeFile(t, dir+"/out.svg", "old")
	symlink(t, src, dir+"/alias.svg")
	tool(t, "printf '<svg/>'")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	for _, path := range []string{src, dir + "/alias.svg", dir, dir + "/missing/../new.svg"} {
		providertest.Refuses(t, Provider, newCall(t, "optimize", flags{"force": "true"}, src, path), usage, dir)
	}
	for _, precision := range []string{"-1", "11"} {
		providertest.Refuses(t, Provider, newCall(t, "optimize", flags{"precision": precision}, src, dir+"/new.svg"), usage, dir)
	}
	providertest.Refuses(t, Provider, newCall(t, "optimize", nil, dir+"/missing/../a.svg", dir+"/new.svg"), usage, dir)
	c := newCall(t, "optimize", nil, src, dest)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
	c.Flags["force"] = "true"
	c.Flags["dry-run"] = "true"
	if o := write(t.Context(), c); len(o.Errors) != 0 || o.Data.(fields)["overwrite"] != true {
		t.Fatal(o)
	}
	checkFile(t, dest, "old")
	delete(c.Flags, "dry-run")
	if o := write(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	checkFile(t, dest, "<svg/>")
	checkCount(t, dir, 3)
}

func TestPathsAndConfig(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	symlink(t, "real/sub", "link")
	writeFile(t, "svgo.config.js", "throw new Error('project config')")
	writeFile(t, "real/a.svg", "<svg/>")
	writeFile(t, "a.svg", "invalid")
	writeFile(t, "-a.svg", "<svg/>")
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	for _, tc := range []struct{ src, dest, precision string }{
		{"link/../a.svg", "link/../out.svg", "0"},
		{"-a.svg", "-out.svg", "10"},
	} {
		tool(t, `[ "$1" = --config ] && [ "$(/bin/cat "$2")" = 'export default {}' ] || exit 1
 [ "$4" = --precision ] && [ "$5" = `+tc.precision+` ] || exit 1
 printf '<svg/>'`)
		c := newCall(t, "optimize", flags{"precision": tc.precision, "dry-run": "true"}, tc.src, tc.dest)
		if o := write(t.Context(), c); len(o.Errors) != 0 {
			t.Fatal(o)
		}
		if _, err := os.Stat(tc.dest); !os.IsNotExist(err) {
			t.Fatal(err)
		}
		delete(c.Flags, "dry-run")
		if o := write(t.Context(), c); len(o.Errors) != 0 {
			t.Fatal(o)
		}
		checkFile(t, tc.dest, "<svg/>")
		info, err := os.Stat(tc.dest)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatal(info, err)
		}
	}
	checkFile(t, "real/out.svg", "<svg/>")
	if _, err := os.Stat("out.svg"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	tool(t, "exit 1")
	providertest.Refuses(t, Provider, newCall(t, "optimize", nil, "-a.svg", "real/fail.svg"), contract.Verdict{Lead: contract.Runtime, Exit: 1}, "real", scratch)
	checkCount(t, scratch, 0)
}
