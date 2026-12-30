package client

import (
	"errors"
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

type fakeDeviceInfo struct {
	os.FileInfo
	stat syscall.Stat_t
}

func (f fakeDeviceInfo) Sys() any { return &f.stat }

func TestChangedAfterPlan(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Chdir(t.TempDir())
		c := Client{Files: map[string]os.FileInfo{}}
		for _, p := range []string{"a", "b"} {
			if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			c.Files[p] = info
		}
		plan, err := c.Plan(t.Context(), Matches{Groups: [][]string{{"a", "b"}}, Duplicates: 1}, "hardlink")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, []byte("two"), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := c.Files[name].ModTime()
		if err = os.Chtimes(name, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if c.Apply(t.Context(), provider.Call{}, plan) == nil {
			t.Fatal("changed file accepted")
		}
		data, err := os.ReadFile(name)
		if err != nil || string(data) != "two" || !same("b", c.Files["b"]) {
			t.Fatal("changed file touched")
		}
	}
}

func TestAliasAfterPlanStopsWholeBatch(t *testing.T) {
	t.Chdir(t.TempDir())
	c := Client{Files: map[string]os.FileInfo{}}
	for _, path := range []string{"a", "b", "c"} {
		if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		c.Files[path] = info
	}
	plan, err := c.Plan(t.Context(), Matches{Groups: [][]string{{"a", "b", "c"}}, Duplicates: 2}, "hardlink")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Link("c", "outside"); err != nil {
		t.Fatal(err)
	}
	if err = c.Apply(t.Context(), provider.Call{}, plan); !errors.Is(err, ErrLinked) {
		t.Fatal(err)
	}
	if !same("b", c.Files["b"]) || !same("c", c.Files["c"]) || !same("outside", c.Files["c"]) {
		t.Fatal("batch changed before refusal")
	}
}

func TestPlanCrossDeviceRefusal(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, p := range []string{"a", "b"} {
		if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	aInfo, err := os.Stat("a")
	if err != nil {
		t.Fatal(err)
	}
	bInfo, err := os.Stat("b")
	if err != nil {
		t.Fatal(err)
	}
	bStat := *bInfo.Sys().(*syscall.Stat_t)
	bStat.Dev = aInfo.Sys().(*syscall.Stat_t).Dev + 1
	c := Client{
		Files: map[string]os.FileInfo{
			"a": aInfo,
			"b": fakeDeviceInfo{FileInfo: bInfo, stat: bStat},
		},
	}
	_, err = c.Plan(t.Context(), Matches{Groups: [][]string{{"a", "b"}}, Duplicates: 1}, "hardlink")
	if !errors.Is(err, ErrDevice) {
		t.Fatalf("got %v, want ErrDevice", err)
	}
	aNow, err := os.Stat("a")
	if err != nil || !os.SameFile(aInfo, aNow) {
		t.Fatalf("file a changed: %v", err)
	}
	bNow, err := os.Stat("b")
	if err != nil || !os.SameFile(bInfo, bNow) || os.SameFile(aNow, bNow) {
		t.Fatalf("file b changed or linked: %v", err)
	}
	for _, p := range []string{"a", "b"} {
		data, err := os.ReadFile(p)
		if err != nil || string(data) != "one" {
			t.Fatalf("%s content changed: %v %q", p, err, string(data))
		}
	}
}
