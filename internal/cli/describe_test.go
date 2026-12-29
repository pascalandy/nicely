package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
)

func describeHost(t *testing.T) host {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("NCLY_LANG", "en")
	t.Setenv("NCLY_JSON", "1")
	t.Setenv("NCLY_NO_INPUT", "1")
	write := func(file, body string) {
		if err := os.WriteFile(filepath.Join(dir, "ncly-"+file), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, slug := range []string{"demo", "broken", "shared-a", "shared-b"} {
		write(slug, "")
	}
	write("demo.toml", `format_version=1
contract_version=1
domain="demo"
[[commands]]
path="demo"
summary="demo.summary"
[[commands]]
path="demo item"
summary="demo.summary"
[[commands]]
path="demo item show"
summary="demo.summary"
args=[{name="index",summary="demo.summary",type="integer",minimum=0}]
flags=[{name="rate",value="n",summary="demo.summary",type="number",maximum=0.0}]
`)
	if err := os.Mkdir(filepath.Join(dir, "ncly-demo.locales"), 0o700); err != nil {
		t.Fatal(err)
	}
	write("demo.locales/en.toml", `["demo.summary"]
description="fixture"
other="Show an item"
`)
	return newHost(nil)
}

func TestDescribeLoadsOnlyTarget(t *testing.T) {
	h := describeHost(t)
	core := newRoot(catalogs.Printer("en"), command.Globals{}, nil, nil)
	for _, tc := range []struct{ args, want []string }{
		{[]string{"describe", "demo", "item", "show"}, []string{"demo"}},
		{[]string{"--json", "describe", "--depth", "1", "demo item show"}, []string{"demo"}},
		{[]string{"describe", "--depth=1", "--", "demo", "item show"}, []string{"demo"}},
		{[]string{"describe", "demo", "--help"}, nil},
		{[]string{"help", "describe"}, nil},
		{[]string{"describe", "unknown"}, nil},
		{[]string{"describe", "completion", "zsh"}, nil},
		{[]string{"describe", "shared"}, []string{"shared-a", "shared-b"}},
		{[]string{"describe", "shared", "b"}, []string{"shared-b"}},
		{[]string{"describe", "--json"}, []string{"broken", "demo", "shared-a", "shared-b"}},
	} {
		c, _, _ := core.Find(tc.args)
		providers := neededProviders(h, core, command.Scan(c, tc.args))
		var got []string
		for _, p := range providers {
			got = append(got, p.slug)
			if p.slug == "demo" && p.broken != nil {
				t.Fatal(p.broken)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v: loaded %v, want %v", tc.args, got, tc.want)
		}
	}
}

func describeJSON(t *testing.T, exit int, args ...string) []byte {
	t.Helper()
	file := func() *os.File {
		f, err := os.CreateTemp(t.TempDir(), "stream")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	out, errOut := file(), file()
	code := Main(append([]string{"describe", "--json"}, args...), nil, nil, out, errOut)
	read := func(f *os.File) []byte {
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	stdout, stderr := read(out), read(errOut)
	if code != exit || exit == 0 && len(stderr) > 0 || exit != 0 && len(stdout) > 0 {
		t.Fatalf("%v: exit %d stdout %s stderr %s", args, code, stdout, stderr)
	}
	if exit != 0 {
		return stderr
	}
	return stdout
}

func TestDescribeDepth(t *testing.T) {
	describeHost(t)
	paths := func(args ...string) string {
		var result listing
		if err := json.Unmarshal(describeJSON(t, 0, args...), &result); err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, e := range result.Commands {
			paths = append(paths, e.Path)
		}
		return strings.Join(paths, ",")
	}
	if got := paths(); got != "auth,auth grant,auth login,auth logout,auth revoke,auth status,completion,completion bash,completion fish,completion zsh,demo,demo item,demo item show,describe,doctor,run,run list,run view" {
		t.Fatal(got)
	}
	if got := paths("--depth", "1"); got != "auth,completion,demo,describe,doctor,run" {
		t.Fatal(got)
	}
	if got := paths("demo", "--depth=1"); got != "demo,demo item" {
		t.Fatal(got)
	}
	if got := paths("demo", "--depth", "9223372036854775807"); got != "demo,demo item,demo item show" {
		t.Fatal(got)
	}
	if refusal := describeJSON(t, 2, "--depth", "0"); !bytes.Contains(refusal, []byte(`"code":"USAGE_INVALID"`)) || !bytes.Contains(refusal, []byte(`"contract_version":1`)) {
		t.Fatal(string(refusal))
	}
}

func TestDescribeLeafAndZeroBounds(t *testing.T) {
	describeHost(t)
	leaf := describeJSON(t, 0, "demo", "item", "show")
	for _, args := range [][]string{{"demo item show"}, {"--depth", "1", "demo", "item", "show"}, {"--", "demo item", "show"}} {
		if got := describeJSON(t, 0, args...); !bytes.Equal(leaf, got) {
			t.Errorf("%v: %s", args, got)
		}
	}
	for _, snippet := range []string{`"minimum":0`, `"maximum":0`, `"path":"demo item show"`} {
		if !bytes.Contains(leaf, []byte(snippet)) {
			t.Errorf("missing %s in %s", snippet, leaf)
		}
	}
	if refusal := describeJSON(t, 78, "broken"); !bytes.Contains(refusal, []byte("EXTENSION_INVALID")) {
		t.Fatal(string(refusal))
	}
}
